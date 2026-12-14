namespace Homeschool;

public enum Dest
{
    Clases,
    Chat,
    Salidas,
    Proyectos,
    Portafolios,
    Progresos,
    Programa,
    Perfil,
    Estudiantes,
    Tutores,
    Usuarios,
    Claves,
    Agentes,
    Preparacion,
}

public static class DestRules
{
    public static string Label(Dest dest) => dest switch
    {
        Dest.Clases => "Clases",
        Dest.Chat => "Chat",
        Dest.Salidas => "Salidas",
        Dest.Proyectos => "Proyectos",
        Dest.Portafolios => "Portafolios",
        Dest.Progresos => "Progresos",
        Dest.Programa => "Programa",
        Dest.Perfil => "Perfil",
        Dest.Estudiantes => "Estudiantes",
        Dest.Tutores => "Tutores",
        Dest.Usuarios => "Usuarios",
        Dest.Claves => "Claves de API",
        Dest.Agentes => "Agentes de IA",
        Dest.Preparacion => "Preparación",
        _ => dest.ToString(),
    };

    public static string Glyph(Dest dest) => dest switch
    {
        Dest.Clases => "\uE7BE",
        Dest.Chat => "\uE720",
        Dest.Salidas => "\uE805",
        Dest.Proyectos => "\uE7B8",
        Dest.Portafolios => "\uE8B7",
        Dest.Progresos => "\uE9F3",
        Dest.Programa => "\uE8F1",
        Dest.Perfil => "\uE77B",
        Dest.Estudiantes => "\uE716",
        Dest.Tutores => "\uE8D4",
        Dest.Usuarios => "\uE779",
        Dest.Claves => "\uE8D7",
        Dest.Agentes => "\uE99A",
        Dest.Preparacion => "\uE70F",
        _ => "\uE7C3",
    };

    public static bool Allowed(Dest dest, string role) => dest switch
    {
        Dest.Perfil or Dest.Estudiantes => role is "tutor" or "coordinator" or "admin",
        Dest.Tutores => role is "coordinator" or "admin",
        Dest.Usuarios or Dest.Claves or Dest.Agentes or Dest.Preparacion => role == "admin",
        _ => true,
    };
}

public sealed record ClassTarget(string Student, string Day, string Section, int Sheet);

public sealed record ActivityQuestion(int Sheet, string Id, double X, double Y, double W, double H, double PromptH, double InkX = 0, double InkY = 0, double InkW = 0, double InkH = 0);

public sealed record RegionReading(string Key, string Prompt, string Answer, bool Correct, string Narration, int Score, string Image, string Steps);

public sealed record PlaceCard(string Title, string Text, string Code, string Fit, int Stars, bool Best);

public sealed record LessonCard(int PlanDay, string Section, string Label, string Tema, string Topic,
    string CanDo, IReadOnlyList<string> Activities, bool HasSheet);

public sealed record CompareRow(string Id, string Code, string Learning, IReadOnlyList<PlaceCard> Places, LessonCard? Lesson);

public sealed record CompareGroup(string Id, string Title, IReadOnlyList<CompareRow> Rows);

public sealed record CompareArea(string Area, string Title, string Grade, IReadOnlyList<CompareGroup> Groups);
