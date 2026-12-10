using System.Net.WebSockets;
using System.Text;
using System.Text.Json.Nodes;

namespace Homeschool;

public sealed class InkRoom
{
    readonly SiteClient _api;
    readonly string _path;
    readonly Action<JsonObject> _onMessage;
    readonly Action _onMissed;
    readonly object _gate = new();
    readonly Queue<JsonObject> _out = new();
    readonly Dictionary<string, CancellationTokenSource> _pending = new();
    ClientWebSocket? _socket;
    CancellationTokenSource _life = new();
    int _seq;
    string _conn = "";
    volatile bool _ready;
    volatile bool _fallback;
    int _retryMs = 1000;

    public InkRoom(SiteClient api, string path, Action<JsonObject> onMessage, Action onMissed)
    {
        _api = api;
        _path = path;
        _onMessage = onMessage;
        _onMissed = onMissed;
    }

    public bool Live => _ready && !_life.IsCancellationRequested;
    public int Waiting
    {
        get
        {
            lock (_gate) return _out.Count + _pending.Count;
        }
    }

    public void Start()
    {
        var send = new Thread(SendLoop) { IsBackground = true, Name = "ink-send" };
        send.Start();
        _ = OpenSocketAsync();
    }

    public void Offer(JsonObject message) => Offer(message, track: false);

    public void OfferTracked(JsonObject message)
    {
        Offer(message, track: true);
    }

    public void Close()
    {
        _life.Cancel();
        try { _socket?.Abort(); } catch { /* already closed */ }
    }

    void Offer(JsonObject message, bool track)
    {
        lock (_gate)
        {
            if (_out.Count > 240)
            {
                var kept = _out.Where(item => item["op"]?.ToString() != "points").ToList();
                _out.Clear();
                foreach (var item in kept) _out.Enqueue(item);
            }
            _out.Enqueue(message);
        }
        if (!track) return;
        var op = message["op"]?.ToString() ?? "";
        var id = op == "erase" ? "erase" : message["id"]?.ToString() ?? "";
        if (id.Length == 0) return;
        var cts = new CancellationTokenSource();
        lock (_gate) _pending[id] = cts;
        _ = WatchAck(id, cts);
    }

    async Task WatchAck(string id, CancellationTokenSource cts)
    {
        try
        {
            await Task.Delay(2000, cts.Token);
        }
        catch
        {
            return;
        }
        var missed = false;
        lock (_gate) missed = _pending.Remove(id);
        if (missed && !_life.IsCancellationRequested) _onMissed();
    }

    async Task OpenSocketAsync()
    {
        if (_life.IsCancellationRequested) return;
        var socket = await _api.OpenInkSocketAsync(_path, _life.Token);
        if (socket == null)
        {
            OpenEvents();
            return;
        }
        _socket = socket;
        _fallback = false;
        TraceLog.Event("ink-room", "open");
        var hello = new JsonObject { ["op"] = "hello", ["seq"] = _seq };
        var bytes = Encoding.UTF8.GetBytes(hello.ToJsonString());
        await socket.SendAsync(bytes, WebSocketMessageType.Text, true, _life.Token);
        _ = ReadSocketAsync(socket);
    }

    async Task ReadSocketAsync(ClientWebSocket socket)
    {
        var buffer = new byte[64 * 1024];
        var hold = new MemoryStream();
        try
        {
            while (!_life.IsCancellationRequested && socket.State == WebSocketState.Open)
            {
                var result = await socket.ReceiveAsync(buffer, _life.Token);
                if (result.MessageType == WebSocketMessageType.Close) break;
                hold.Write(buffer, 0, result.Count);
                if (!result.EndOfMessage) continue;
                Take(Encoding.UTF8.GetString(hold.ToArray()));
                hold.SetLength(0);
            }
        }
        catch (Exception ex)
        {
            TraceLog.Event("ink-room", "fail " + ex.GetType().Name);
        }
        if (!_life.IsCancellationRequested) OpenEvents();
    }

    void OpenEvents()
    {
        if (_life.IsCancellationRequested || _fallback) return;
        _fallback = true;
        _ready = false;
        _socket = null;
        _ = EventsLoopAsync();
    }

    async Task EventsLoopAsync()
    {
        while (!_life.IsCancellationRequested)
        {
            try
            {
                using var response = await _api.OpenEventsAsync(_path + "&seq=" + _seq, _life.Token);
                if (!response.IsSuccessStatusCode) throw new InvalidOperationException("sse " + (int)response.StatusCode);
                using var stream = await response.Content.ReadAsStreamAsync(_life.Token);
                using var reader = new StreamReader(stream);
                while (!_life.IsCancellationRequested)
                {
                    var line = await reader.ReadLineAsync(_life.Token);
                    if (line == null) break;
                    if (!line.StartsWith("data:", StringComparison.Ordinal)) continue;
                    Take(line["data:".Length..].Trim());
                }
            }
            catch (Exception ex)
            {
                TraceLog.Event("ink-room", "sse-err " + ex.GetType().Name);
            }
            if (_life.IsCancellationRequested) break;
            var wait = _retryMs;
            _retryMs = Math.Min(wait * 2, 15_000);
            try { await Task.Delay(wait, _life.Token); } catch { break; }
            _ready = false;
            _fallback = false;
            await OpenSocketAsync();
            break;
        }
    }

    void Take(string raw)
    {
        JsonObject? message;
        try
        {
            message = JsonNode.Parse(raw) as JsonObject;
        }
        catch
        {
            return;
        }
        if (message == null) return;
        var op = message["op"]?.ToString() ?? "";
        if (message["seq"] is JsonValue seqValue && seqValue.TryGetValue<int>(out var seq) && seq > _seq)
            _seq = seq;
        if (op == "hello")
        {
            _conn = message["conn"]?.ToString() ?? "";
            _ready = true;
            _retryMs = 1000;
        }
        if (op == "ack")
        {
            var id = message["id"]?.ToString() ?? "";
            CancellationTokenSource? cts = null;
            lock (_gate)
            {
                if (_pending.Remove(id, out var found)) cts = found;
            }
            cts?.Cancel();
        }
        try { _onMessage(message); }
        catch (Exception ex) { TraceLog.Event("ink-room", "apply-err " + ex.GetType().Name); }
    }

    void SendLoop()
    {
        var backoff = 400;
        while (!_life.IsCancellationRequested)
        {
            JsonObject? next = null;
            lock (_gate)
            {
                if (_ready && _out.Count > 0) next = _out.Dequeue();
            }
            if (next != null) next = MergePoints(next);
            if (next == null)
            {
                Thread.Sleep(40);
                continue;
            }
            var socket = _socket;
            if (socket != null && !_fallback && socket.State == WebSocketState.Open)
            {
                var bytes = Encoding.UTF8.GetBytes(next.ToJsonString());
                try
                {
                    socket.SendAsync(bytes, WebSocketMessageType.Text, true, CancellationToken.None).GetAwaiter().GetResult();
                }
                catch
                {
                    lock (_gate) _out.Enqueue(next);
                    OpenEvents();
                }
                continue;
            }
            if (_conn.Length > 0)
            {
                next["conn"] = _conn;
                if (_api.PostInkAsync(_path, next.ToJsonString()).GetAwaiter().GetResult())
                {
                    backoff = 400;
                }
                else
                {
                    lock (_gate) _out.Enqueue(next);
                    Thread.Sleep(backoff);
                    backoff = Math.Min(backoff * 2, 5000);
                }
                continue;
            }
            lock (_gate) _out.Enqueue(next);
            Thread.Sleep(40);
        }
    }

    JsonObject MergePoints(JsonObject first)
    {
        if (first["op"]?.ToString() != "points") return first;
        var id = first["id"]?.ToString() ?? "";
        if (first["pts"] is not JsonArray pts) return first;
        lock (_gate)
        {
            while (_out.Count > 0)
            {
                var peek = _out.Peek();
                if (peek["op"]?.ToString() != "points" || peek["id"]?.ToString() != id) break;
                if (peek["pts"] is not JsonArray more) break;
                if (pts.Count + more.Count > InkSvg.PointBatch) break;
                _out.Dequeue();
                foreach (var point in more) pts.Add(point?.DeepClone());
            }
        }
        return first;
    }
}
