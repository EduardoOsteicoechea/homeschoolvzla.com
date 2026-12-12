using System.Text.Json.Nodes;

namespace Homeschool;

public static class CompareParse
{
    public static CompareArea? Area(string raw)
    {
        var root = JsonRead.Object(raw);
        var groupsNode = JsonRead.Array(root, "groups");
        if (groupsNode == null) return null;
        var groups = new List<CompareGroup>();
        foreach (var node in groupsNode)
        {
            if (node is not JsonObject group) continue;
            var rows = new List<CompareRow>();
            if (group["rows"] is JsonArray rowNodes)
            {
                foreach (var rowNode in rowNodes)
                {
                    var row = Row(rowNode as JsonObject);
                    if (row != null) rows.Add(row);
                }
            }
            groups.Add(new CompareGroup(JsonRead.Str(group, "id"), JsonRead.Str(group, "title"), rows));
        }
        if (groups.Count == 0) return null;
        return new CompareArea(JsonRead.Str(root, "area"), JsonRead.Str(root, "title"), JsonRead.Str(root, "grade"), groups);
    }

    public static CompareRow? ClassRow(string raw)
    {
        var root = JsonRead.Object(raw);
        if (root == null) return null;
        if (root["places"] is JsonArray) return Row(root);
        if (root["rows"] is JsonArray rows && rows.Count > 0) return Row(rows[0] as JsonObject);
        return null;
    }

    static CompareRow? Row(JsonObject? row)
    {
        if (row == null) return null;
        var places = new List<PlaceCard>();
        if (row["places"] is JsonArray nodes)
        {
            foreach (var node in nodes)
            {
                places.Add(new PlaceCard(
                    JsonRead.Str(node, "title"),
                    JsonRead.Str(node, "text"),
                    JsonRead.Str(node, "code"),
                    JsonRead.Str(node, "fitLabel"),
                    JsonRead.Int(node, "stars"),
                    JsonRead.Bool(node, "best")));
            }
        }
        LessonCard? lesson = null;
        if (row["lesson"] is JsonObject lessonNode)
        {
            lesson = new LessonCard(
                JsonRead.Int(lessonNode, "planDay"),
                JsonRead.Str(lessonNode, "section"),
                JsonRead.Str(lessonNode, "label"),
                JsonRead.Str(lessonNode, "tema"),
                JsonRead.Str(lessonNode, "topic"),
                JsonRead.Str(lessonNode, "canDo"),
                JsonRead.Array(lessonNode, "activities")?.Select(item => item?.ToString() ?? "").ToArray() ?? [],
                JsonRead.Bool(lessonNode, "hasSheet"));
        }
        return new CompareRow(JsonRead.Str(row, "id"), JsonRead.Str(row, "code"), JsonRead.Str(row, "learning"), places, lesson);
    }
}
