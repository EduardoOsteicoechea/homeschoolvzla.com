using System.Text.Json.Nodes;

namespace Homeschool;

public static class ActionLog
{
    const long MaxBytes = 2_000_000;
    static readonly object Gate = new();
    static DeskStore? _store;

    public static void Start(DeskStore store)
    {
        _store = store;
        Write("app", "start");
    }

    public static void Write(string action, string detail)
    {
        try
        {
            var store = _store;
            if (store == null) return;
            var line = new JsonObject
            {
                ["t"] = DateTime.UtcNow.ToString("o"),
                ["action"] = action,
                ["detail"] = Clean(detail),
            }.ToJsonString();
            lock (Gate)
            {
                var path = store.Full("logs/actions.jsonl");
                var dir = Path.GetDirectoryName(path);
                if (!string.IsNullOrEmpty(dir)) Directory.CreateDirectory(dir);
                if (File.Exists(path) && new FileInfo(path).Length > MaxBytes)
                {
                    var older = store.Full("logs/actions-prev.jsonl");
                    if (File.Exists(older)) File.Delete(older);
                    File.Move(path, older);
                }
                File.AppendAllText(path, line + "\n");
            }
        }
        catch
        {
            // The log must not close the window.
        }
    }

    public static void Crash(Exception ex)
    {
        Write("crash", ex.GetType().Name + " " + ex.Message);
        try
        {
            var store = _store;
            if (store == null) return;
            var body = new JsonObject
            {
                ["t"] = DateTime.UtcNow.ToString("o"),
                ["type"] = ex.GetType().FullName ?? ex.GetType().Name,
                ["message"] = Clean(ex.Message),
                ["stack"] = Clean(ex.ToString()),
            };
            lock (Gate) store.WriteText("logs/crash.json", body.ToJsonString());
        }
        catch
        {
            // A crash file is optional.
        }
    }

    static string Clean(string text)
    {
        var flat = text.Replace('\n', ' ').Replace('\r', ' ');
        return flat.Length > 2000 ? flat[..2000] : flat;
    }
}
