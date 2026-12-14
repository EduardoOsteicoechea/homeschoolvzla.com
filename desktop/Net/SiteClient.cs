using System.Net;
using System.Net.Http;
using System.Net.Http.Headers;
using System.Net.WebSockets;
using System.Text;
using System.Text.Json;
using System.Text.Json.Nodes;

namespace Homeschool;

public sealed record HttpResult(int Code, string Body)
{
    public bool Ok => Code is >= 200 and <= 299;
}

public sealed class SiteClient : IDisposable
{
    public const string BaseUrl = "https://homeschoolvzla.com";

    readonly CookieContainer _cookies = new();
    readonly HttpClientHandler _handler;
    readonly HttpClient _http;
    readonly HttpClient _stream;
    readonly SemaphoreSlim _refreshLock = new(1, 1);
    readonly SemaphoreSlim _io = new(1, 1);
    readonly DeskStore _store;
    DateTime _refreshed = DateTime.MinValue;
    DateTime _refreshFailed = DateTime.MinValue;
    string? _csrf;

    public SiteClient(DeskStore store)
    {
        _store = store;
        _handler = new HttpClientHandler
        {
            CookieContainer = _cookies,
            UseCookies = true,
            AutomaticDecompression = DecompressionMethods.All,
        };
        LoadCookies();
        _http = new HttpClient(_handler, disposeHandler: false)
        {
            BaseAddress = new Uri(BaseUrl),
            Timeout = TimeSpan.FromSeconds(30),
        };
        _stream = new HttpClient(_handler, disposeHandler: false)
        {
            BaseAddress = new Uri(BaseUrl),
            Timeout = Timeout.InfiniteTimeSpan,
        };
    }

    public bool SessionLost { get; private set; }
    public event Action? SessionLostEvent;

    public void SessionBack()
    {
        SessionLost = false;
        _refreshFailed = DateTime.MinValue;
    }

    public Task<bool> TryRefreshAsync() => RefreshAsync();

    public string CookieSummary()
    {
        var names = new List<string>();
        foreach (Cookie cookie in _cookies.GetCookies(new Uri(BaseUrl + "/")))
        {
            if (cookie.Expired) continue;
            var name = cookie.Name.StartsWith("__Host-", StringComparison.Ordinal) ? cookie.Name["__Host-".Length..] : cookie.Name;
            names.Add(name);
        }
        return names.Count == 0 ? "none" : string.Join(",", names);
    }

    public void ClearSession()
    {
        foreach (Cookie cookie in _cookies.GetCookies(new Uri(BaseUrl + "/")))
            cookie.Expired = true;
        _store.Delete("session/cookies.json");
        _csrf = null;
    }

    public Task<bool> HealthOkAsync() => GetAsync("/api/health").ContinueWith(t => t.Result.Ok);

    public Task<HttpResult> GetAsync(string path) => SendAsync(() => GetRequest(path));

    public Task<HttpResult> GetQueryAsync(string path, IReadOnlyDictionary<string, string> query)
    {
        var joiner = path.Contains('?') ? "&" : "?";
        var built = path + joiner + string.Join("&", query.Select(pair =>
            Uri.EscapeDataString(pair.Key) + "=" + Uri.EscapeDataString(pair.Value)));
        return GetAsync(built);
    }

    public async Task<byte[]?> GetBytesAsync(string path, IReadOnlyDictionary<string, string> query)
    {
        var joiner = path.Contains('?') ? "&" : "?";
        var built = query.Count == 0
            ? path
            : path + joiner + string.Join("&", query.Select(pair =>
                Uri.EscapeDataString(pair.Key) + "=" + Uri.EscapeDataString(pair.Value)));
        using var response = await Exchange(GetRequest(built));
        if (response.StatusCode == HttpStatusCode.Unauthorized)
        {
            if (!await RefreshAsync()) return null;
            using var again = await Exchange(GetRequest(built));
            if (!again.IsSuccessStatusCode) return null;
            return await again.Content.ReadAsByteArrayAsync();
        }
        if (!response.IsSuccessStatusCode) return null;
        return await response.Content.ReadAsByteArrayAsync();
    }

    public async Task<string?> CsrfAsync(bool force = false)
    {
        if (!force && !string.IsNullOrEmpty(_csrf)) return _csrf;
        var result = await SendAsync(() => GetRequest("/api/auth/csrf"), refresh: false);
        if (!result.Ok) return null;
        var token = ReadString(result.Body, "csrf");
        if (string.IsNullOrEmpty(token)) return null;
        _csrf = token;
        return token;
    }

    public Task<HttpResult> PostJsonAsync(string path, string json) =>
        SendJsonAsync(HttpMethod.Post, path, json);

    public Task<HttpResult> PutJsonAsync(string path, string json) =>
        SendJsonAsync(HttpMethod.Put, path, json);

    public Task<HttpResult> PatchJsonAsync(string path, string json) =>
        SendJsonAsync(HttpMethod.Patch, path, json);

    public async Task<HttpResult> SendJsonAsync(HttpMethod method, string path, string json)
    {
        var token = await CsrfAsync();
        if (string.IsNullOrEmpty(token)) return new HttpResult(0, "");
        var result = await SendAsync(() => JsonRequest(method, path, json, token));
        if (result.Code is 401 or 403)
        {
            _csrf = null;
            token = await CsrfAsync(force: true);
            if (string.IsNullOrEmpty(token)) return result;
            result = await SendAsync(() => JsonRequest(method, path, json, token), refresh: false);
        }
        return result;
    }

    public async Task<HttpResult> PostMultipartAsync(string path, MultipartFormDataContent body)
    {
        var token = await CsrfAsync();
        if (string.IsNullOrEmpty(token)) return new HttpResult(0, "");
        return await SendAsync(() =>
        {
            var request = new HttpRequestMessage(HttpMethod.Post, path) { Content = body };
            Stamp(request, token);
            return request;
        });
    }

    public async Task<bool> PostLogAsync(string line)
    {
        var text = line.Trim();
        if (text.Length == 0) return false;
        if (text.Length > 400) text = text[..400];
        var payload = new JsonObject
        {
            ["client"] = "desktop",
            ["lines"] = new JsonArray(text),
        }.ToJsonString();
        for (var attempt = 0; attempt < 2; attempt++)
        {
            var token = await CsrfAsync(force: attempt > 0);
            if (string.IsNullOrEmpty(token)) return false;
            HttpResult result;
            try
            {
                using var cts = new CancellationTokenSource(TimeSpan.FromSeconds(8));
                using var request = JsonRequest(HttpMethod.Post, "/api/android/logs", payload, token);
                using var response = await Exchange(request, cts.Token);
                result = new HttpResult((int)response.StatusCode, "");
            }
            catch
            {
                return false;
            }
            if (result.Ok) return true;
            if (result.Code is 401 or 403)
            {
                _csrf = null;
                continue;
            }
            return false;
        }
        return false;
    }

    public async Task<bool> PostInkAsync(string pathAndQuery, string body)
    {
        try
        {
            using var request = new HttpRequestMessage(HttpMethod.Post, pathAndQuery)
            {
                Content = new StringContent(body, Encoding.UTF8, "application/json"),
            };
            Stamp(request, null);
            using var response = await Exchange(request);
            if (response.StatusCode == HttpStatusCode.Unauthorized && await RefreshAsync())
            {
                using var again = new HttpRequestMessage(HttpMethod.Post, pathAndQuery)
                {
                    Content = new StringContent(body, Encoding.UTF8, "application/json"),
                };
                Stamp(again, null);
                using var retry = await Exchange(again);
                return retry.IsSuccessStatusCode;
            }
            return response.IsSuccessStatusCode;
        }
        catch (Exception ex)
        {
            TraceLog.Event("ink-room", "post-err " + ex.GetType().Name);
            return false;
        }
    }

    public async Task<ClientWebSocket?> OpenInkSocketAsync(string pathAndQuery, CancellationToken cancel)
    {
        var socket = new ClientWebSocket();
        socket.Options.Cookies = _cookies;
        socket.Options.SetRequestHeader("Origin", BaseUrl);
        socket.Options.KeepAliveInterval = TimeSpan.FromSeconds(20);
        var uri = new Uri("wss://" + new Uri(BaseUrl).Host + pathAndQuery);
        try
        {
            await _io.WaitAsync(cancel);
            try { await socket.ConnectAsync(uri, cancel); }
            finally { _io.Release(); }
            return socket;
        }
        catch (Exception ex)
        {
            TraceLog.Event("ink-room", "fail " + ex.GetType().Name);
            socket.Dispose();
            if (await RefreshAsync())
            {
                var retry = new ClientWebSocket();
                retry.Options.Cookies = _cookies;
                retry.Options.SetRequestHeader("Origin", BaseUrl);
                retry.Options.KeepAliveInterval = TimeSpan.FromSeconds(20);
                try
                {
                    await _io.WaitAsync(cancel);
                    try { await retry.ConnectAsync(uri, cancel); }
                    finally { _io.Release(); }
                    return retry;
                }
                catch (Exception again)
                {
                    TraceLog.Event("ink-room", "fail " + again.GetType().Name);
                    retry.Dispose();
                }
            }
            return null;
        }
    }

    public Task<HttpResponseMessage> OpenEventsAsync(string pathAndQuery, CancellationToken cancel)
    {
        var request = new HttpRequestMessage(HttpMethod.Get, pathAndQuery);
        request.Headers.Accept.Add(new MediaTypeWithQualityHeaderValue("text/event-stream"));
        Stamp(request, null);
        return Exchange(request, cancel, HttpCompletionOption.ResponseHeadersRead, _stream);
    }

    public async Task<int> ReplayAsync(JsonObject job)
    {
        var method = job["method"]?.ToString()?.ToUpperInvariant() ?? "";
        var path = job["path"]?.ToString() ?? "";
        var local = job["localPath"]?.ToString() ?? "";
        if (method is not ("PUT" or "POST" or "PATCH" or "DELETE" or "GET")) return 400;
        if (!path.StartsWith('/') || path.StartsWith("//") || path.Contains("://")) return 400;
        var bytes = _store.ReadBytes(local);
        if (bytes == null) return 410;
        if (path == "/api/eoschool/curriculum/homework/answer")
        {
            try
            {
                var doc = JsonNode.Parse(Encoding.UTF8.GetString(bytes)) as JsonObject;
                if (doc != null && doc["merge"] == null)
                {
                    doc["merge"] = true;
                    bytes = Encoding.UTF8.GetBytes(doc.ToJsonString());
                }
            }
            catch
            {
                // The body stays as it was stored.
            }
        }
        string? token = null;
        if (method != "GET")
        {
            token = await CsrfAsync();
            if (string.IsNullOrEmpty(token)) return 0;
        }
        try
        {
            using var request = new HttpRequestMessage(new HttpMethod(method), path);
            Stamp(request, token);
            var kind = job["kind"]?.ToString() ?? "";
            if (kind == "photo")
            {
                var form = new MultipartFormDataContent();
                form.Add(new StringContent(job["studentKey"]?.ToString() ?? ""), "studentKey");
                form.Add(new StringContent(job["dayId"]?.ToString() ?? ""), "dayId");
                form.Add(new StringContent(job["sectionId"]?.ToString() ?? ""), "sectionId");
                var slot = job["slot"]?.ToString() ?? "";
                if (slot.Length > 0) form.Add(new StringContent(slot), "slot");
                var file = new ByteArrayContent(bytes);
                file.Headers.ContentType = new MediaTypeHeaderValue("image/jpeg");
                form.Add(file, "photo", "photo.jpg");
                request.Content = form;
            }
            else if (method is not ("GET" or "DELETE"))
            {
                var type = kind == "doc" ? "application/json" : "application/octet-stream";
                request.Content = new ByteArrayContent(bytes);
                request.Content.Headers.ContentType = new MediaTypeHeaderValue(type);
            }
            using var response = await Exchange(request);
            return (int)response.StatusCode;
        }
        catch
        {
            return 0;
        }
    }

    public void Dispose()
    {
        _http.Dispose();
        _stream.Dispose();
        _handler.Dispose();
        _refreshLock.Dispose();
        _io.Dispose();
    }

    async Task<bool> RefreshAsync()
    {
        var asked = DateTime.UtcNow;
        await _refreshLock.WaitAsync();
        try
        {
            if (_refreshed >= asked.AddSeconds(-10)) return true;
            if (_refreshFailed >= asked.AddSeconds(-30)) return false;
            var token = await CsrfBareAsync();
            var code = 0;
            if (!string.IsNullOrEmpty(token))
            {
                try
                {
                    using var request = JsonRequest(HttpMethod.Post, "/api/auth/refresh", "{}", token);
                    using var response = await Exchange(request);
                    code = (int)response.StatusCode;
                }
                catch
                {
                    code = 0;
                }
            }
            var ok = code is >= 200 and <= 299 or 409;
            TraceLog.Event("session", "refresh code=" + code);
            ActionLog.Write("session", "refresh " + code);
            if (ok)
            {
                _refreshed = DateTime.UtcNow;
                SessionLost = false;
                _csrf = null;
            }
            else
            {
                _refreshFailed = DateTime.UtcNow;
            }
            if (code == 401 && !SessionLost)
            {
                SessionLost = true;
                SessionLostEvent?.Invoke();
            }
            return ok;
        }
        finally
        {
            _refreshLock.Release();
        }
    }

    async Task<string?> CsrfBareAsync()
    {
        try
        {
            using var response = await Exchange(GetRequest("/api/auth/csrf"));
            if (!response.IsSuccessStatusCode) return null;
            var body = await response.Content.ReadAsStringAsync();
            return ReadString(body, "csrf");
        }
        catch
        {
            return null;
        }
    }

    async Task<HttpResult> SendAsync(Func<HttpRequestMessage> build, bool refresh = true)
    {
        try
        {
            using var request = build();
            var path = request.RequestUri?.IsAbsoluteUri == true
                ? request.RequestUri.AbsolutePath
                : request.RequestUri?.OriginalString ?? "";
            using var response = await Exchange(request);
            if (refresh && response.StatusCode == HttpStatusCode.Unauthorized && !path.StartsWith("/api/auth/", StringComparison.Ordinal))
            {
                if (await RefreshAsync())
                {
                    using var again = build();
                    using var retry = await Exchange(again);
                    return new HttpResult((int)retry.StatusCode, await retry.Content.ReadAsStringAsync());
                }
            }
            return new HttpResult((int)response.StatusCode, await response.Content.ReadAsStringAsync());
        }
        catch (Exception ex)
        {
            var detail = ex.Message.Replace('\n', ' ').Replace('\r', ' ');
            if (detail.Length > 80) detail = detail[..80];
            TraceLog.Event("http-err", ex.GetType().Name + " " + detail);
            ActionLog.Write("http", "fail " + ex.GetType().Name + " " + detail);
            return new HttpResult(0, "");
        }
    }

    static HttpRequestMessage GetRequest(string path)
    {
        var request = new HttpRequestMessage(HttpMethod.Get, path);
        request.Headers.Accept.Add(new MediaTypeWithQualityHeaderValue("application/json"));
        Stamp(request, null);
        return request;
    }

    static HttpRequestMessage JsonRequest(HttpMethod method, string path, string json, string token)
    {
        var request = new HttpRequestMessage(method, path)
        {
            Content = new StringContent(json, Encoding.UTF8, "application/json"),
        };
        request.Headers.Accept.Add(new MediaTypeWithQualityHeaderValue("application/json"));
        Stamp(request, token);
        return request;
    }

    static void Stamp(HttpRequestMessage request, string? csrf)
    {
        request.Headers.TryAddWithoutValidation("Origin", BaseUrl);
        request.Headers.TryAddWithoutValidation("Referer", BaseUrl + "/");
        if (!string.IsNullOrEmpty(csrf))
            request.Headers.TryAddWithoutValidation("X-CSRF-Token", csrf);
    }

    async Task<HttpResponseMessage> Exchange(HttpRequestMessage request, CancellationToken cancel = default, HttpCompletionOption option = HttpCompletionOption.ResponseContentRead, HttpClient? client = null)
    {
        await _io.WaitAsync(cancel);
        try
        {
            var response = await (client ?? _http).SendAsync(request, option, cancel);
            SafeRemember();
            var path = request.RequestUri?.IsAbsoluteUri == true
                ? request.RequestUri.PathAndQuery
                : request.RequestUri?.OriginalString ?? "";
            ActionLog.Write("http", request.Method.Method + " " + path + " " + (int)response.StatusCode);
            return response;
        }
        finally
        {
            _io.Release();
        }
    }

    void SafeRemember()
    {
        try { Remember(); }
        catch { /* A cookie file must not turn a finished response into a failure. */ }
    }

    void Remember()
    {
        try
        {
            var list = new JsonArray();
            foreach (Cookie cookie in _cookies.GetCookies(new Uri(BaseUrl + "/")))
            {
                if (cookie.Expired) continue;
                list.Add(new JsonObject
                {
                    ["name"] = cookie.Name,
                    ["value"] = cookie.Value,
                    ["path"] = string.IsNullOrEmpty(cookie.Path) ? "/" : cookie.Path,
                    ["expires"] = cookie.Expires == DateTime.MinValue ? "" : cookie.Expires.ToUniversalTime().ToString("o"),
                });
            }
            _store.WriteText("session/cookies.json", list.ToJsonString());
        }
        catch
        {
            // A failed cookie file must not break the request that just succeeded.
        }
    }

    void LoadCookies()
    {
        var raw = _store.ReadText("session/cookies.json");
        if (string.IsNullOrWhiteSpace(raw)) return;
        try
        {
            var list = JsonNode.Parse(raw) as JsonArray;
            if (list == null) return;
            var uri = new Uri(BaseUrl + "/");
            foreach (var node in list)
            {
                if (node is not JsonObject row) continue;
                var name = row["name"]?.ToString();
                var value = row["value"]?.ToString();
                if (string.IsNullOrEmpty(name) || value == null) continue;
                var cookie = new Cookie(name, value, row["path"]?.ToString() ?? "/", uri.Host)
                {
                    Secure = true,
                    HttpOnly = true,
                };
                if (DateTime.TryParse(row["expires"]?.ToString(), out var expires) && expires > DateTime.UtcNow)
                    cookie.Expires = expires;
                _cookies.Add(uri, cookie);
            }
        }
        catch
        {
            // A broken cookie file just means the person has to enter again.
        }
    }

    static string? ReadString(string json, string key)
    {
        try
        {
            var obj = JsonNode.Parse(json) as JsonObject;
            var value = obj?[key]?.ToString();
            return string.IsNullOrWhiteSpace(value) ? null : value;
        }
        catch
        {
            return null;
        }
    }
}
