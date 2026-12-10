using System.Text;
using System.Text.Json.Nodes;

namespace Homeschool;

public sealed class DeskStore
{
    public string Root { get; } = Path.Combine(
        Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),
        "homeschoolvzla");

    public string Full(string relative)
    {
        var clean = relative.Replace('\\', '/').TrimStart('/');
        if (clean.Contains("..", StringComparison.Ordinal)) throw new InvalidOperationException("ruta");
        return Path.Combine(Root, clean.Replace('/', Path.DirectorySeparatorChar));
    }

    public void WriteText(string relative, string text)
    {
        var path = Full(relative);
        Directory.CreateDirectory(Path.GetDirectoryName(path)!);
        File.WriteAllText(path, text, Encoding.UTF8);
    }

    public void WriteBytes(string relative, byte[] bytes)
    {
        var path = Full(relative);
        Directory.CreateDirectory(Path.GetDirectoryName(path)!);
        File.WriteAllBytes(path, bytes);
    }

    public string? ReadText(string relative)
    {
        var path = Full(relative);
        return File.Exists(path) ? File.ReadAllText(path, Encoding.UTF8) : null;
    }

    public byte[]? ReadBytes(string relative)
    {
        var path = Full(relative);
        return File.Exists(path) ? File.ReadAllBytes(path) : null;
    }

    public void Delete(string relative)
    {
        var path = Full(relative);
        if (File.Exists(path)) File.Delete(path);
    }

    public string Doc(string collection, string id) =>
        "docs/" + Safe(collection) + "/" + Safe(id) + ".json";

    public IReadOnlyList<string> QueueFiles()
    {
        var dir = Full("queue");
        if (!Directory.Exists(dir)) return Array.Empty<string>();
        return Directory.GetFiles(dir, "*.json").OrderBy(path => path, StringComparer.Ordinal).ToArray();
    }

    public void Enqueue(JsonObject job)
    {
        var name = DateTime.UtcNow.ToString("yyyyMMddHHmmssfff") + "-" + Guid.NewGuid().ToString("N")[..8] + ".json";
        WriteText("queue/" + name, job.ToJsonString());
    }

    public static string Safe(string value)
    {
        var chars = value.Select(ch => char.IsLetterOrDigit(ch) || ch is '_' or '-' ? ch : '_').ToArray();
        var text = new string(chars).Trim('_');
        return text.Length == 0 ? "x" : text;
    }
}
