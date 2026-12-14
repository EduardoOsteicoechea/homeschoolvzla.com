using System.Text.Json.Nodes;

namespace Homeschool;

public sealed record QueueReport(bool Online, int Sent, int Failed, int Pending);

public sealed class UploadQueue
{
    static readonly HashSet<int> DropCodes = new() { 400, 404, 409, 410, 413, 422 };
    readonly DeskStore _store;
    readonly SiteClient _api;
    readonly object _gate = new();
    bool _offlineNoted;

    public UploadQueue(DeskStore store, SiteClient api)
    {
        _store = store;
        _api = api;
    }

    public int Count => _store.QueueFiles().Count;

    public QueueReport Run()
    {
        lock (_gate) return RunLocked();
    }

    QueueReport RunLocked()
    {
        var waiting = _store.QueueFiles();
        if (waiting.Count == 0) return new QueueReport(true, 0, 0, 0);
        if (!_api.HealthOkAsync().GetAwaiter().GetResult())
        {
            if (!_offlineNoted) TraceLog.Event("queue-run", "offline pending=" + waiting.Count);
            _offlineNoted = true;
            return new QueueReport(false, 0, 0, waiting.Count);
        }
        _offlineNoted = false;
        var newest = new Dictionary<string, (string File, JsonObject Job)>(StringComparer.Ordinal);
        foreach (var file in waiting)
        {
            JsonObject? job = null;
            try
            {
                job = JsonNode.Parse(File.ReadAllText(file)) as JsonObject;
            }
            catch
            {
                job = null;
            }
            if (job == null)
            {
                File.Delete(file);
                continue;
            }
            var target = (job["method"]?.ToString() ?? "") + " " + (job["path"]?.ToString() ?? "") + " " + (job["localPath"]?.ToString() ?? "");
            if (newest.TryGetValue(target, out var older) && (job["kind"]?.ToString() ?? "") != "photo")
            {
                if (File.Exists(older.File)) File.Delete(older.File);
            }
            newest[target] = (file, job);
        }
        var sent = 0;
        var failed = 0;
        foreach (var (file, job) in newest.Values)
        {
            var code = 0;
            try
            {
                code = _api.ReplayAsync(job).GetAwaiter().GetResult();
            }
            catch
            {
                code = 0;
            }
            if (code is >= 200 and <= 299)
            {
                File.Delete(file);
                sent += 1;
                continue;
            }
            if ((job["kind"]?.ToString() ?? "") == "photo")
                TraceLog.Event("photo", "status " + code);
            if (DropCodes.Contains(code))
            {
                File.Delete(file);
                continue;
            }
            failed += 1;
            if (code == 0) break;
        }
        var pending = _store.QueueFiles().Count;
        TraceLog.Event("queue-run", "sent=" + sent + " failed=" + failed + " pending=" + pending);
        return new QueueReport(true, sent, failed, pending);
    }
}
