using System.Text.Json.Nodes;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Media;
using System.Windows.Media.Imaging;

namespace Homeschool;

public sealed class SalidasView : StackPanel, ILiveView
{
    readonly AppModel _model;
    readonly StackPanel _list = new();
    readonly TextBox _date = Chrome.Box("Fecha aaaa-mm-dd");
    readonly TextBox _place = Chrome.Box("Lugar");
    readonly TextBox _objective = Chrome.Box("Objetivo");
    readonly TextBox _subject = Chrome.Box("Materia");
    readonly TextBox _notes = Chrome.Box("Notas");

    public SalidasView(AppModel model)
    {
        _model = model;
        Margin = new Thickness(12);
        Children.Add(Chrome.Word("Descargar alumnos", () => model.Pull("/api/eoschool/curriculum/students", new Dictionary<string, string>(), model.Store.Doc("students", "list"))));
        Children.Add(StudentBar.Build(model));
        Children.Add(Chrome.Word("Descargar salidas", () => model.Pull("/api/eoschool/curriculum/progress", new Dictionary<string, string> { ["studentKey"] = model.StudentKey }, model.Store.Doc("progress", model.StudentKey))));
        Children.Add(_list);
        Children.Add(Label("Fecha aaaa-mm-dd", _date));
        Children.Add(Label("Lugar", _place));
        Children.Add(Label("Objetivo", _objective));
        Children.Add(Label("Materia", _subject));
        Children.Add(Label("Notas", _notes));
        Children.Add(Chrome.Word("Guardar salida", Save));
        Pull();
    }

    public void Pull() => Fill(_list, _model);

    public static void Fill(StackPanel list, AppModel model)
    {
        list.Children.Clear();
        var progress = JsonRead.Object(model.Store.ReadText(model.Store.Doc("progress", model.StudentKey)));
        if (progress?["outings"] is not JsonArray rows) return;
        foreach (var node in rows)
        {
            var id = JsonRead.Str(node, "id");
            list.Children.Add(Chrome.Card(JsonRead.Str(node, "place"), string.Join("\n", new[] { JsonRead.Str(node, "date"), JsonRead.Str(node, "subject"), JsonRead.Str(node, "objective"), JsonRead.Str(node, "notes") }.Where(line => line.Length > 0))));
            list.Children.Add(Chrome.Word("Quitar", () =>
            {
                var next = new JsonArray();
                foreach (var item in rows)
                {
                    if (JsonRead.Str(item, "id") != id && item != null) next.Add(item.DeepClone());
                }
                SaveOutings(model, progress, next);
            }));
        }
    }

    void Save()
    {
        if (_model.StudentKey.Length == 0 || _date.Text.Length != 10 || _place.Text.Trim().Length == 0) return;
        var progress = JsonRead.Object(_model.Store.ReadText(_model.Store.Doc("progress", _model.StudentKey))) ?? new JsonObject();
        var next = new JsonArray();
        if (progress["outings"] is JsonArray rows)
        {
            foreach (var item in rows)
                if (item != null) next.Add(item.DeepClone());
        }
        var month = _date.Text.Length >= 7 ? _date.Text.Substring(5, 2) : "01";
        next.Add(new JsonObject
        {
            ["id"] = Guid.NewGuid().ToString("N")[..12],
            ["date"] = _date.Text,
            ["semester"] = string.CompareOrdinal(month, "06") <= 0 ? 1 : 2,
            ["place"] = _place.Text.Trim(),
            ["objective"] = _objective.Text.Trim(),
            ["subject"] = _subject.Text.Trim(),
            ["notes"] = _notes.Text.Trim(),
        });
        SaveOutings(_model, progress, next);
    }

    static void SaveOutings(AppModel model, JsonObject progress, JsonArray outings)
    {
        var year = JsonRead.Str(progress, "outingYear");
        if (year.Length == 0) year = "2026";
        progress["outings"] = outings;
        progress["outingYear"] = year;
        var body = new JsonObject { ["studentKey"] = model.StudentKey, ["year"] = year, ["outings"] = outings.DeepClone() };
        model.SaveLocalAndQueue(model.Store.Doc("progress", model.StudentKey), progress.ToJsonString(), "PUT", "/api/eoschool/curriculum/outings", "docs/outing_put/" + DeskStore.Safe(model.StudentKey) + ".json", body.ToJsonString());
    }

    static StackPanel Label(string name, TextBox box)
    {
        var stack = new StackPanel();
        stack.Children.Add(new TextBlock { Text = name, Margin = new Thickness(0, 8, 0, 0) });
        stack.Children.Add(box);
        return stack;
    }
}

public sealed class ProyectosView : StackPanel, ILiveView
{
    readonly AppModel _model;
    readonly StackPanel _list = new();
    readonly TextBox _first = Chrome.Box("Enlace del semestre 1");
    readonly TextBox _second = Chrome.Box("Enlace del semestre 2");

    public ProyectosView(AppModel model)
    {
        _model = model;
        Margin = new Thickness(12);
        Children.Add(Chrome.Word("Descargar alumnos", () => model.Pull("/api/eoschool/curriculum/students", new Dictionary<string, string>(), model.Store.Doc("students", "list"))));
        Children.Add(StudentBar.Build(model));
        Children.Add(Chrome.Word("Descargar proyectos", () => model.Pull("/api/eoschool/curriculum/progress", new Dictionary<string, string> { ["studentKey"] = model.StudentKey }, model.Store.Doc("progress", model.StudentKey))));
        Children.Add(_list);
        Children.Add(_first);
        Children.Add(_second);
        Children.Add(Chrome.Word("Guardar proyectos", Save));
        Pull();
    }

    public void Pull()
    {
        _list.Children.Clear();
        var progress = JsonRead.Object(_model.Store.ReadText(_model.Store.Doc("progress", _model.StudentKey)));
        if (progress?["semesterWorks"] is not JsonArray works) return;
        foreach (var node in works)
            _list.Children.Add(Chrome.Card("Semestre " + JsonRead.Int(node, "semester"), JsonRead.Str(node, "driveUrl")));
    }

    void Save()
    {
        var progress = JsonRead.Object(_model.Store.ReadText(_model.Store.Doc("progress", _model.StudentKey))) ?? new JsonObject();
        var next = new JsonArray();
        if (_first.Text.StartsWith("https://", StringComparison.Ordinal))
            next.Add(new JsonObject { ["semester"] = 1, ["driveUrl"] = _first.Text.Trim() });
        if (_second.Text.StartsWith("https://", StringComparison.Ordinal))
            next.Add(new JsonObject { ["semester"] = 2, ["driveUrl"] = _second.Text.Trim() });
        progress["semesterWorks"] = next;
        var body = new JsonObject { ["studentKey"] = _model.StudentKey, ["works"] = next.DeepClone() };
        _model.SaveLocalAndQueue(_model.Store.Doc("progress", _model.StudentKey), progress.ToJsonString(), "PUT", "/api/eoschool/curriculum/semester-works", "docs/semester_put/" + DeskStore.Safe(_model.StudentKey) + ".json", body.ToJsonString());
    }
}

public sealed class PortafoliosView : StackPanel, ILiveView
{
    readonly AppModel _model;
    readonly StackPanel _list = new();
    int _semester = 1;

    public PortafoliosView(AppModel model)
    {
        _model = model;
        Margin = new Thickness(12);
        Children.Add(Chrome.Word("Descargar alumnos", () => model.Pull("/api/eoschool/curriculum/students", new Dictionary<string, string>(), model.Store.Doc("students", "list"))));
        Children.Add(StudentBar.Build(model));
        var sem = new StackPanel { Orientation = Orientation.Horizontal };
        sem.Children.Add(Chrome.Word("Semestre 1", () => { _semester = 1; Pull(); }));
        sem.Children.Add(Chrome.Word("Semestre 2", () => { _semester = 2; Pull(); }));
        Children.Add(sem);
        Children.Add(Chrome.Word("Descargar portafolio", Download));
        Children.Add(_list);
        Pull();
    }

    public void Pull()
    {
        _list.Children.Clear();
        var local = _model.Store.Doc("portfolio", _model.StudentKey + "_" + _semester);
        var sheets = JsonRead.Array(JsonRead.Object(_model.Store.ReadText(local)), "sheets");
        if (sheets == null) return;
        foreach (var node in sheets)
        {
            var day = JsonRead.Int(node, "day");
            var section = JsonRead.Str(node, "section");
            var sheet = JsonRead.Int(node, "sheet");
            var image = "media/portfolio_" + DeskStore.Safe(_model.StudentKey) + "_" + day + "_" + DeskStore.Safe(section) + "_" + sheet + ".webp";
            _list.Children.Add(Chrome.Card(JsonRead.Str(node, "label").Length == 0 ? "Día " + day : JsonRead.Str(node, "label"), Subjects.Label(section)));
            var bytes = _model.Store.ReadBytes(image);
            if (bytes is { Length: > 0 })
            {
                var picture = new Image { Source = SheetRaster.Bitmap(bytes), Width = 240, Stretch = Stretch.Uniform };
                _list.Children.Add(picture);
            }
            var d = day;
            var s = section;
            var n = sheet;
            var path = image;
            _list.Children.Add(Chrome.Word("Descargar hoja", () => _model.PullImage(
                "/api/eoschool/curriculum/portfolio-sheets/image",
                new Dictionary<string, string> { ["studentKey"] = _model.StudentKey, ["day"] = d.ToString(), ["section"] = s, ["sheet"] = n.ToString() },
                path)));
        }
    }

    void Download() => _model.Pull(
        "/api/eoschool/curriculum/portfolio-sheets",
        new Dictionary<string, string> { ["studentKey"] = _model.StudentKey, ["semester"] = _semester.ToString() },
        _model.Store.Doc("portfolio", _model.StudentKey + "_" + _semester));
}

public sealed class ProgresosView : StackPanel, ILiveView
{
    readonly AppModel _model;
    public ProgresosView(AppModel model)
    {
        _model = model;
        Margin = new Thickness(12);
        Children.Add(Chrome.Word("Descargar alumnos", () => model.Pull("/api/eoschool/curriculum/students", new Dictionary<string, string>(), model.Store.Doc("students", "list"))));
        Children.Add(StudentBar.Build(model));
        Children.Add(Chrome.Word("Descargar progreso", () => model.Pull("/api/eoschool/curriculum/progress", new Dictionary<string, string> { ["studentKey"] = model.StudentKey }, model.Store.Doc("progress", model.StudentKey))));
        Pull();
    }

    public void Pull()
    {
        while (Children.Count > 3) Children.RemoveAt(Children.Count - 1);
        var progress = JsonRead.Object(_model.Store.ReadText(_model.Store.Doc("progress", _model.StudentKey)));
        var counts = new Dictionary<string, int>();
        if (progress?["sectionsDone"] is JsonArray done)
        {
            foreach (var node in done)
            {
                var mark = node?.ToString() ?? "";
                var section = mark.Contains(':') ? mark[(mark.LastIndexOf(':') + 1)..] : mark;
                counts[section] = counts.GetValueOrDefault(section) + 1;
            }
        }
        if (counts.Count == 0) Children.Add(Chrome.Note("No hay materias marcadas en la copia."));
        foreach (var (section, count) in counts)
            Children.Add(Chrome.Card(Subjects.Label(section), count + " marcas"));
    }
}

public sealed class PerfilView : StackPanel, ILiveView
{
    readonly AppModel _model;
    readonly TextBox _phone = Chrome.Box("Teléfono");
    readonly TextBox _whatsapp = Chrome.Box("WhatsApp");
    readonly TextBox _city = Chrome.Box("Ciudad");

    public PerfilView(AppModel model)
    {
        _model = model;
        Margin = new Thickness(12);
        Children.Add(Chrome.Word("Descargar perfil", () => model.Pull("/api/auth/me", new Dictionary<string, string>(), model.Store.Doc("users", "session"))));
        Children.Add(_phone);
        Children.Add(_whatsapp);
        Children.Add(_city);
        Children.Add(Chrome.Word("Guardar perfil", Save));
        Pull();
    }

    public void Pull()
    {
        var session = JsonRead.Object(_model.Store.ReadText(_model.Store.Doc("users", "session")));
        if (_phone.Text.Length == 0) _phone.Text = JsonRead.Str(session, "phone");
        if (_whatsapp.Text.Length == 0) _whatsapp.Text = JsonRead.Str(session, "whatsapp");
        if (_city.Text.Length == 0) _city.Text = JsonRead.Str(session, "city");
    }

    void Save()
    {
        var session = JsonRead.Object(_model.Store.ReadText(_model.Store.Doc("users", "session"))) ?? new JsonObject();
        session["phone"] = _phone.Text.Trim();
        session["whatsapp"] = _whatsapp.Text.Trim();
        session["city"] = _city.Text.Trim();
        var patch = new JsonObject
        {
            ["phone"] = _phone.Text.Trim(),
            ["whatsapp"] = _whatsapp.Text.Trim(),
            ["nationality"] = JsonRead.Str(session, "nationality"),
            ["country"] = JsonRead.Str(session, "country"),
            ["state"] = JsonRead.Str(session, "state"),
            ["city"] = _city.Text.Trim(),
            ["municipality"] = JsonRead.Str(session, "municipality"),
            ["parish"] = JsonRead.Str(session, "parish"),
        };
        _model.SaveLocalAndQueue(_model.Store.Doc("users", "session"), session.ToJsonString(), "PATCH", "/api/auth/profile", "docs/users/profile-patch.json", patch.ToJsonString());
    }
}

public sealed class EstudiantesView : StackPanel, ILiveView
{
    readonly AppModel _model;
    readonly StackPanel _list = new();
    public EstudiantesView(AppModel model)
    {
        _model = model;
        Margin = new Thickness(12);
        Children.Add(Chrome.Word("Descargar estudiantes", () => model.Pull("/api/eoschool/curriculum/students", new Dictionary<string, string>(), model.Store.Doc("students", "list"))));
        Children.Add(_list);
        Pull();
    }

    public void Pull()
    {
        _list.Children.Clear();
        var students = JsonRead.Array(JsonRead.Object(_model.Store.ReadText(_model.Store.Doc("students", "list"))), "students");
        if (students == null) return;
        foreach (var node in students)
        {
            var key = JsonRead.Str(node, "studentKey");
            _list.Children.Add(Chrome.Card(JsonRead.Str(node, "displayName").Length == 0 ? key : JsonRead.Str(node, "displayName"), JsonRead.Str(node, "grade") + " · " + key));
            var grade = Chrome.Box("Grado de " + key, JsonRead.Str(node, "grade"));
            _list.Children.Add(grade);
            var id = key;
            _list.Children.Add(Chrome.Word("Guardar ficha", () =>
            {
                var body = new JsonObject { ["grade"] = grade.Text.Trim() }.ToJsonString();
                _model.SaveLocalAndQueue(_model.Store.Doc("students", "list"), _model.Store.ReadText(_model.Store.Doc("students", "list")) ?? "{}", "PATCH", "/api/eoschool/curriculum/students/" + id, "docs/student_put/" + DeskStore.Safe(id) + ".json", body);
            }));
        }
    }
}

public sealed class TutoresView : StackPanel, ILiveView
{
    readonly AppModel _model;
    readonly StackPanel _list = new();
    public TutoresView(AppModel model)
    {
        _model = model;
        Margin = new Thickness(12);
        Children.Add(Chrome.Word("Descargar tutores", () => model.Pull("/api/eoschool/curriculum/my-tutors", new Dictionary<string, string>(), model.Store.Doc("tutors", "mine"))));
        Children.Add(_list);
        Pull();
    }

    public void Pull()
    {
        _list.Children.Clear();
        var tutors = JsonRead.Array(JsonRead.Object(_model.Store.ReadText(_model.Store.Doc("tutors", "mine"))), "tutors");
        if (tutors == null) return;
        foreach (var node in tutors)
        {
            var names = new List<string>();
            if (node is JsonObject obj && obj["students"] is JsonArray children)
            {
                foreach (var child in children)
                {
                    var name = JsonRead.Str(child, "displayName");
                    if (name.Length == 0) name = JsonRead.Str(child, "studentKey");
                    if (name.Length > 0) names.Add(name);
                }
            }
            _list.Children.Add(Chrome.Card(JsonRead.Str(node, "displayName"), JsonRead.Str(node, "email") + "\n" + string.Join(", ", names)));
        }
    }
}

public sealed class UsuariosView : StackPanel, ILiveView
{
    readonly AppModel _model;
    readonly StackPanel _list = new();
    readonly TextBox _email = Chrome.Box("Correo");
    readonly TextBox _user = Chrome.Box("Usuario");
    readonly TextBox _password = Chrome.Box("Contraseña");
    readonly TextBox _role = Chrome.Box("Rol", "tutor");
    readonly TextBox _tutor = Chrome.Box("Id del tutor");
    readonly TextBox _students = Chrome.Box("Alumnos, separados por coma");

    public UsuariosView(AppModel model)
    {
        _model = model;
        Margin = new Thickness(12);
        Children.Add(Chrome.Word("Descargar cuentas", () => model.Pull("/api/eoschool/curriculum/tutors", new Dictionary<string, string>(), model.Store.Doc("accounts", "admin"))));
        Children.Add(_list);
        Children.Add(new TextBlock { Text = "Nueva cuenta", FontSize = 16, Margin = new Thickness(0, 12, 0, 0) });
        Children.Add(_email);
        Children.Add(_user);
        Children.Add(_password);
        Children.Add(_role);
        Children.Add(Chrome.Word("Crear cuenta", Create));
        Children.Add(new TextBlock { Text = "Asignar alumnos a un tutor", FontSize = 16, Margin = new Thickness(0, 12, 0, 0) });
        Children.Add(_tutor);
        Children.Add(_students);
        Children.Add(Chrome.Word("Asignar", Assign));
        Pull();
    }

    public void Pull()
    {
        _list.Children.Clear();
        var accounts = JsonRead.Array(JsonRead.Object(_model.Store.ReadText(_model.Store.Doc("accounts", "admin"))), "accounts");
        if (accounts == null) accounts = JsonRead.Array(JsonRead.Object(_model.Store.ReadText(_model.Store.Doc("accounts", "admin"))), "tutors");
        if (accounts == null) return;
        foreach (var node in accounts)
            _list.Children.Add(Chrome.Card(JsonRead.Str(node, "displayName").Length == 0 ? JsonRead.Str(node, "username") : JsonRead.Str(node, "displayName"), JsonRead.Str(node, "role") + " · " + JsonRead.Str(node, "email")));
    }

    void Create()
    {
        if (!_email.Text.Contains('@') || _password.Text.Length < 8) return;
        var body = new JsonObject
        {
            ["email"] = _email.Text.Trim(),
            ["username"] = _user.Text.Trim(),
            ["password"] = _password.Text,
            ["role"] = _role.Text.Trim(),
        }.ToJsonString();
        _model.SaveLocalAndQueue(_model.Store.Doc("accounts", "admin"), _model.Store.ReadText(_model.Store.Doc("accounts", "admin")) ?? "{}", "POST", "/api/auth/register", "docs/accounts/register.json", body);
        _password.Text = "";
    }

    void Assign()
    {
        if (_tutor.Text.Trim().Length == 0) return;
        var keys = new JsonArray();
        foreach (var key in _students.Text.Split(','))
        {
            var clean = key.Trim();
            if (clean.Length > 0) keys.Add(clean);
        }
        var body = new JsonObject { ["studentKeys"] = keys }.ToJsonString();
        _model.SaveLocalAndQueue(_model.Store.Doc("accounts", "admin"), _model.Store.ReadText(_model.Store.Doc("accounts", "admin")) ?? "{}", "PUT", "/api/eoschool/curriculum/tutors/" + _tutor.Text.Trim() + "/students", "docs/accounts/assign.json", body);
    }
}

public sealed class ClavesView : StackPanel, ILiveView
{
    readonly AppModel _model;
    readonly StackPanel _list = new();
    readonly TextBox _label = Chrome.Box("Nombre de la clave");

    public ClavesView(AppModel model)
    {
        _model = model;
        Margin = new Thickness(12);
        Children.Add(Chrome.Word("Descargar claves", () => model.Pull("/api/auth/api-keys", new Dictionary<string, string>(), model.Store.Doc("keys", "list"))));
        Children.Add(_list);
        Children.Add(_label);
        Children.Add(Chrome.Word("Crear clave", () =>
        {
            if (_label.Text.Trim().Length == 0) return;
            model.CreateKey(_label.Text.Trim());
            _label.Text = "";
        }));
        Pull();
    }

    public void Pull()
    {
        _list.Children.Clear();
        if (_model.FreshToken.Length > 0)
            _list.Children.Add(Chrome.Card("Clave nueva, se muestra una sola vez", _model.FreshToken));
        var keys = JsonRead.Array(JsonRead.Object(_model.Store.ReadText(_model.Store.Doc("keys", "list"))), "keys");
        if (keys == null) return;
        foreach (var node in keys)
        {
            var revoked = JsonRead.Bool(node, "revoked");
            _list.Children.Add(Chrome.Card(JsonRead.Str(node, "label"), JsonRead.Str(node, "prefix") + (revoked ? " · revocada" : "")));
            if (!revoked)
            {
                var id = JsonRead.Str(node, "id");
                _list.Children.Add(Chrome.Word("Revocar", () => _model.SaveLocalAndQueue(
                    _model.Store.Doc("keys", "list"),
                    _model.Store.ReadText(_model.Store.Doc("keys", "list")) ?? "{}",
                    "POST",
                    "/api/auth/api-keys/" + id + "/revoke",
                    "docs/keys/revoke.json",
                    "{}")));
            }
        }
    }
}

public sealed class AgentesView : DockPanel, ILiveView
{
    readonly AppModel _model;
    readonly StackPanel _lines = new();
    string _scope = "global";

    public AgentesView(AppModel model)
    {
        _model = model;
        var grades = Chrome.Bar();
        DockPanel.SetDock(grades, Dock.Left);
        grades.Children.Add(Chrome.Word("3er", () => { }));
        var subjects = Chrome.Bar();
        DockPanel.SetDock(subjects, Dock.Left);
        subjects.Children.Add(Chrome.Word("Todas", () => Select("global")));
        foreach (var (id, label) in Subjects.All)
        {
            var scope = id;
            subjects.Children.Add(Chrome.Word(label, () => Select(scope)));
        }
        subjects.Children.Add(Chrome.Word("Específicos", () => Select("specific")));
        Children.Add(grades);
        Children.Add(subjects);
        var main = new StackPanel { Margin = new Thickness(12) };
        main.Children.Add(_lines);
        main.Children.Add(Chrome.Word("Añadir criterio", () =>
        {
            if (_scope == "specific") return;
            _lines.Children.Add(Row(_lines.Children.Count, ""));
        }));
        Children.Add(new ScrollViewer { Content = main });
        model.LoadCriteria();
        Pull();
    }

    public void Pull() => Select(_scope);

    void Select(string scope)
    {
        _scope = scope;
        _lines.Children.Clear();
        if (scope == "specific")
        {
            _model.LoadClassCriteriaList();
            var classes = JsonRead.Array(JsonRead.Object(_model.ClassCriteriaList), "classes");
            if (classes == null)
            {
                _lines.Children.Add(Chrome.Note("Todavía no hay criterios de una clase."));
                return;
            }
            foreach (var (id, label) in Subjects.All)
            {
                var mine = classes.Where(node => JsonRead.Str(node, "section") == id).ToList();
                if (mine.Count == 0) continue;
                _lines.Children.Add(new TextBlock { Text = label, FontWeight = FontWeights.Bold, Margin = new Thickness(0, 8, 0, 0) });
                foreach (var row in mine)
                {
                    _lines.Children.Add(new TextBlock { Text = "Día " + JsonRead.Int(row, "day") });
                    if (row is JsonObject obj && obj["lines"] is JsonArray lines)
                    {
                        foreach (var line in lines)
                            _lines.Children.Add(new TextBlock { Text = line?.ToString() ?? "", TextWrapping = TextWrapping.Wrap });
                    }
                }
            }
            return;
        }
        var doc = JsonRead.Object(_model.CriteriaText);
        JsonArray? saved = scope == "global" ? doc?["global"] as JsonArray : (doc?["sections"] as JsonObject)?[scope] as JsonArray;
        if (saved != null)
        {
            var index = 0;
            foreach (var line in saved)
            {
                _lines.Children.Add(Row(index, line?.ToString() ?? ""));
                index += 1;
            }
        }
    }

    UIElement Row(int index, string text)
    {
        var box = Chrome.Box("Criterio " + (index + 1), text);
        var line = new StackPanel { Orientation = Orientation.Horizontal };
        box.Width = 480;
        line.Children.Add(box);
        line.Children.Add(Chrome.Word("Guardar", () => Commit(index, box.Text)));
        line.Children.Add(Chrome.Word("Quitar", () => Commit(index, "")));
        return line;
    }

    void Commit(int index, string value)
    {
        var doc = JsonRead.Object(_model.CriteriaText) ?? new JsonObject { ["grade"] = "3er-grado", ["global"] = new JsonArray(), ["sections"] = new JsonObject() };
        var current = _scope == "global"
            ? doc["global"] as JsonArray ?? new JsonArray()
            : (doc["sections"] as JsonObject)?[_scope] as JsonArray ?? new JsonArray();
        var next = new JsonArray();
        var i = 0;
        foreach (var line in current)
        {
            if (i == index)
            {
                if (value.Trim().Length > 0) next.Add(value.Trim());
            }
            else if (line != null) next.Add(line.DeepClone());
            i += 1;
        }
        if (index >= current.Count && value.Trim().Length > 0) next.Add(value.Trim());
        if (_scope == "global") doc["global"] = next;
        else
        {
            var sections = doc["sections"] as JsonObject ?? new JsonObject();
            sections[_scope] = next;
            doc["sections"] = sections;
        }
        doc["grade"] = "3er-grado";
        _model.SaveCriteria(doc.ToJsonString());
    }
}
