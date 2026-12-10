using System.Text.Json.Nodes;

namespace Homeschool;

public static class TraceLog
{
    const int Cap = 4000;
    const int Backlog = 400;
    static readonly object Gate = new();
    static readonly List<string> Lines = new();
    static string _last = "";
    static DateTime _lastAt = DateTime.MinValue;
    static int _same;
    static DeskStore? _store;
    static SiteClient? _api;
    static volatile bool _run;
    static int _pause = 200;

    public static void Start(DeskStore store, SiteClient api)
    {
        _store = store;
        _api = api;
        lock (Gate)
        {
            Lines.Clear();
            var raw = store.ReadText("logs/queue.json");
            if (!string.IsNullOrWhiteSpace(raw))
            {
                try
                {
                    if (JsonNode.Parse(raw) is JsonArray array)
                    {
                        foreach (var node in array)
                        {
                            var line = node?.ToString();
                            if (!string.IsNullOrWhiteSpace(line)) Lines.Add(line);
                        }
                    }
                }
                catch
                {
                    // A broken log file starts empty.
                }
            }
            TrimLocked(Backlog, announce: true);
        }
        if (_run) return;
        _run = true;
        var thread = new Thread(Ship) { IsBackground = true, Name = "trace-ship" };
        thread.Start();
    }

    public static void Event(string action, string detail)
    {
        var line = action + " " + detail.Replace('\n', ' ').Replace('\r', ' ');
        lock (Gate)
        {
            var now = DateTime.UtcNow;
            if (line == _last && now - _lastAt < TimeSpan.FromSeconds(30))
            {
                _same += 1;
                return;
            }
            if (_same > 0 && Lines.Count > 0)
                Lines[^1] = Lines[^1] + " (+" + _same + " iguales)";
            _same = 0;
            _last = line;
            _lastAt = now;
            Lines.Add(line);
            if (Lines.Count > Cap) Lines.RemoveRange(0, Lines.Count - Cap);
            SaveLocked();
        }
    }

    public static void SendNow()
    {
        lock (Gate) TrimLocked(Backlog, announce: true);
    }

    static void TrimLocked(int keep, bool announce)
    {
        if (Lines.Count <= keep) return;
        var skipped = Lines.Count - keep;
        Lines.RemoveRange(0, skipped);
        if (announce) Lines.Insert(0, "logs omitidas=" + skipped);
        SaveLocked();
    }

    static void SaveLocked()
    {
        if (_store == null) return;
        var array = new JsonArray();
        foreach (var line in Lines) array.Add(line);
        _store.WriteText("logs/queue.json", array.ToJsonString());
    }

    static void Ship()
    {
        while (_run)
        {
            string? line = null;
            lock (Gate)
            {
                if (Lines.Count > 0)
                {
                    line = Lines[0];
                    if (_same > 0 && Lines.Count == 1)
                        line += " (+" + _same + " iguales)";
                }
            }
            if (line == null || _api == null)
            {
                Thread.Sleep(200);
                continue;
            }
            var sent = false;
            try
            {
                sent = _api.PostLogAsync(line).GetAwaiter().GetResult();
            }
            catch
            {
                sent = false;
            }
            if (sent)
            {
                lock (Gate)
                {
                    if (Lines.Count > 0) Lines.RemoveAt(0);
                    _same = 0;
                    SaveLocked();
                }
                _pause = 200;
            }
            else
            {
                Thread.Sleep(_pause);
                if (_pause < 15_000) _pause *= 2;
            }
        }
    }
}
