using System.Globalization;
using System.Text.Json.Nodes;
using System.Windows;

namespace Homeschool;

public sealed class AppModel
{
    public readonly DeskStore Store = new();
    public readonly SiteClient Api;
    public readonly UploadQueue Queue;
    int _busy;

    public AppModel()
    {
        Api = new SiteClient(Store);
        Queue = new UploadQueue(Store, Api);
        Api.SessionLostEvent += () => Run(() =>
        {
            SignedIn = false;
            Editor = null;
            Store.Delete(Store.Doc("users", "session"));
            Notice = "La sesión venció. Entra de nuevo. Tu tinta sigue guardada en este equipo.";
        });
    }

    public event Action? Changed;

    public bool SignedIn { get; private set; }
    public string Role { get; private set; } = "";
    public string Email { get; private set; } = "";
    public string Notice { get; set; } = "";
    public bool Busy => _busy > 0;
    public bool Dark { get; private set; }
    public string StudentKey { get; private set; } = "";
    public Dest Current { get; private set; } = Dest.Clases;
    public ClassTarget? Editor { get; private set; }
    public string FreshToken { get; private set; } = "";
    public bool ConfirmBase { get; private set; }
    public string ReviewTitle { get; private set; } = "";
    public string ReviewStep { get; private set; } = "";
    public int ReviewDone { get; private set; }
    public int ReviewTotal { get; private set; }
    public bool ReviewOpen { get; private set; }
    public string CriteriaText { get; private set; } = "";
    public string ClassCriteriaList { get; private set; } = "";
    public CompareArea? Comparison { get; private set; }
    public string ComparisonNotice { get; private set; } = "";
    public string WeekTopicId { get; private set; } = "";
    public string AreaId { get; private set; } = "len";
    public CompareRow? ClassCompare { get; private set; }
    public string ClassCompareTitle { get; private set; } = "";
    public int InkVersion { get; private set; }

    List<(string Day, string Section)> _pendingBase = new();
    volatile bool _reviewStop;
    string _reviewJob = "";

    public string SessionLabel => string.Join(" · ", new[] { Email, RoleLabel(Role) }.Where(part => part.Length > 0));

    public void Touch() => Changed?.Invoke();

    public void RestoreLocal()
    {
        ActionLog.Start(Store);
        StudentKey = Store.ReadText("settings/student.txt")?.Trim() ?? "";
        Dark = Store.ReadText("settings/theme.txt") == "dark";
        var saved = Store.ReadText(Store.Doc("users", "session"));
        if (saved != null) ApplySession(saved, offline: true);
        ActionLog.Write("session", SignedIn ? "local role=" + Role + " student=" + (StudentKey.Length == 0 ? "-" : StudentKey) : "local none");
    }

    public async Task RestoreOnlineAsync()
    {
        TraceLog.Start(Store, Api);
        ActionLog.Write("session", "cookies " + Api.CookieSummary());
        var me = await Api.GetAsync("/api/auth/me");
        ActionLog.Write("session", "me " + me.Code);
        if (me.Code == 401 && await Api.TryRefreshAsync())
        {
            me = await Api.GetAsync("/api/auth/me");
            ActionLog.Write("session", "me-after-refresh " + me.Code);
        }
        if (me.Ok)
        {
            ApplySession(me.Body, offline: false);
            return;
        }
        if (me.Code == 0 && SignedIn)
        {
            Notice = "Sesión guardada. Sin respuesta del sitio.";
            Touch();
            return;
        }
        if (me.Code == 401 && SignedIn)
        {
            SignedIn = false;
            Role = "";
            Editor = null;
            Notice = "La sesión venció. Entra de nuevo. Tu tinta sigue guardada en este equipo.";
            Touch();
        }
    }

    public void Login(string email, string password) => Go(async () =>
    {
        if (string.IsNullOrWhiteSpace(email) || password.Length == 0)
        {
            Notice = "Escribe el correo y la contraseña.";
            return;
        }
        Notice = "Entrando…";
        ActionLog.Write("login", "start email=" + email.Trim());
        var token = await Api.CsrfAsync(force: true);
        if (string.IsNullOrEmpty(token))
        {
            Notice = "Sin respuesta del sitio.";
            ActionLog.Write("login", "csrf-fail");
            return;
        }
        var body = new JsonObject { ["email"] = email.Trim(), ["password"] = password }.ToJsonString();
        var posted = await Api.PostJsonAsync("/api/auth/login", body);
        if (!posted.Ok)
        {
            Notice = NoteOf(posted, "No se pudo entrar.");
            ActionLog.Write("login", "fail " + posted.Code);
            return;
        }
        var me = await Api.GetAsync("/api/auth/me");
        if (!me.Ok)
        {
            Notice = NoteOf(me, "No se pudo entrar.");
            ActionLog.Write("login", "me " + me.Code);
            return;
        }
        Api.SessionBack();
        ApplySession(me.Body, offline: false);
        ActionLog.Write("login", "ok role=" + Role);
        await PullAsync("/api/eoschool/curriculum/students", new Dictionary<string, string>(), Store.Doc("students", "list"));
        Notice = "Sesión iniciada.";
    });

    public void Logout() => Go(async () =>
    {
        var token = await Api.CsrfAsync();
        if (!string.IsNullOrEmpty(token))
            await Api.PostJsonAsync("/api/auth/logout", "{}");
        Api.ClearSession();
        Store.Delete(Store.Doc("users", "session"));
        ActionLog.Write("logout", "ok");
        SignedIn = false;
        Role = "";
        Email = "";
        Editor = null;
        Notice = "";
    });

    public void GoDest(Dest dest)
    {
        if (!DestRules.Allowed(dest, Role)) return;
        Current = dest;
        if (dest != Dest.Clases) Editor = null;
        if (dest == Dest.Programa) LoadAreaAsync(AreaId);
        ActionLog.Write("dest", dest.ToString());
        Touch();
    }

    public void ChooseStudent(string key)
    {
        StudentKey = key;
        Store.WriteText("settings/student.txt", key);
        ActionLog.Write("student", key);
        Touch();
    }

    public void ToggleTheme()
    {
        Dark = !Dark;
        Store.WriteText("settings/theme.txt", Dark ? "dark" : "light");
        Touch();
    }

    public void CloseEditor()
    {
        Editor = null;
        Touch();
    }

    public void Upload() => Go(async () =>
    {
        var report = await Task.Run(Queue.Run);
        Notice = !report.Online ? "No hay conexión con el sitio."
            : report.Sent == 0 && report.Failed == 0 ? "No hay envíos pendientes."
            : report.Failed > 0 ? "Algunos envíos siguen en la cola."
            : "Envíos completados.";
    });

    public void SendLogs()
    {
        TraceLog.SendNow();
        Notice = "Enviando logs.";
        Touch();
    }

    public void Pull(string path, IReadOnlyDictionary<string, string> query, string local) =>
        Go(async () =>
        {
            ActionLog.Write("pull", path);
            await PullAsync(path, query, local);
            ActionLog.Write("pull", path + " notice=" + Notice);
        });

    public void OpenClass(string student, string day, string section, int sheet) => Go(async () =>
    {
        ActionLog.Write("open", student + " d=" + day + " s=" + section + " sheet=" + sheet);
        await DownloadClassAsync(student, day, section);
        Editor = new ClassTarget(student, day, section, Math.Max(1, sheet));
        Current = Dest.Clases;
        Notice = "Hoja guardada en este equipo.";
        ActionLog.Write("open", "ready d=" + day + " s=" + section);
    });

    public void DownloadDays(IReadOnlyList<int> days) => Go(async () =>
    {
        if (StudentKey.Length == 0 || days.Count == 0) return;
        var path = Store.Doc("homework", StudentKey);
        var catalog = JsonRead.Object(Store.ReadText(path)) ?? new JsonObject();
        if (catalog["days"] is not JsonArray listed)
        {
            listed = new JsonArray();
            catalog["days"] = listed;
        }
        var pairs = new List<(string Day, string Section)>();
        var failed = false;
        var found = false;
        foreach (var day in days)
        {
            var remote = await Api.GetQueryAsync("/api/eoschool/curriculum/homework", new Dictionary<string, string>
            {
                ["studentKey"] = StudentKey,
                ["planDay"] = day.ToString(),
            });
            if (!remote.Ok)
            {
                failed = true;
                continue;
            }
            var sections = JsonRead.Array(JsonRead.Object(remote.Body), "sections");
            if (sections == null || sections.Count == 0) continue;
            found = true;
            ReplaceCatalogDay(listed, day, sections);
            foreach (var node in sections)
            {
                var id = JsonRead.Str(node, "id");
                if (id.Length == 0) continue;
                if (SheetFiles.HasInk(Store, StudentKey, day.ToString(), id)) continue;
                pairs.Add((day.ToString(), id));
            }
        }
        Store.WriteText(path, catalog.ToJsonString());
        if (pairs.Count == 0)
        {
            Notice = found
                ? "Las hojas de este día ya están en este equipo."
                : failed ? "No se pudo descargar." : "Este día no tiene hojas.";
            return;
        }
        var wrote = 0;
        foreach (var (day, section) in pairs)
        {
            var remote = await Api.GetQueryAsync("/api/eoschool/curriculum/homework", new Dictionary<string, string>
            {
                ["studentKey"] = StudentKey,
                ["planDay"] = day,
                ["section"] = section,
            });
            if (!remote.Ok) continue;
            if (!SheetFiles.HasInk(Store, StudentKey, day, section))
            {
                SheetFiles.Import(Store, StudentKey, day, section, remote.Body);
                wrote += 1;
            }
            SheetFiles.KeepInks(Store, StudentKey, day, section, remote.Body);
        }
        Notice = wrote > 0 ? "Hojas guardadas en este equipo." : "No se pudo descargar.";
    });

    static void ReplaceCatalogDay(JsonArray days, int day, JsonArray sections)
    {
        for (var i = days.Count - 1; i >= 0; i--)
        {
            if (JsonRead.Int(days[i], "planDay") == day) days.RemoveAt(i);
        }
        days.Add(new JsonObject
        {
            ["planDay"] = day,
            ["sections"] = sections.DeepClone(),
        });
    }

    public void AskBase(string student, IReadOnlyList<(string Day, string Section)> pairs, bool inked)
    {
        if (pairs.Count == 0) return;
        if (inked)
        {
            _pendingBase = pairs.ToList();
            ConfirmBase = true;
            Touch();
            return;
        }
        RefreshBase(student, pairs);
    }

    public void ConfirmBaseDownload()
    {
        var pairs = _pendingBase;
        ConfirmBase = false;
        _pendingBase = new();
        RefreshBase(StudentKey, pairs);
    }

    public void CancelBase()
    {
        ConfirmBase = false;
        _pendingBase = new();
        Touch();
    }

    public async Task<bool> PublishInkAsync(ClassTarget target, string svg, bool merge)
    {
        SheetFiles.WriteInk(Store, target.Student, target.Day, target.Section, target.Sheet, svg);
        InkVersion += 1;
        if (!int.TryParse(target.Day, out var day)) return false;
        var body = new JsonObject
        {
            ["studentKey"] = target.Student,
            ["planDay"] = day,
            ["section"] = target.Section,
            ["sheet"] = target.Sheet,
            ["id"] = "hoja",
            ["svg"] = svg,
            ["merge"] = merge,
        };
        var local = "docs/answer_put/" + DeskStore.Safe(target.Student) + "_" + day + "_" + DeskStore.Safe(target.Section) + "_hoja.json";
        Store.WriteText(local, body.ToJsonString());
        var result = await Api.PutJsonAsync("/api/eoschool/curriculum/homework/answer", body.ToJsonString());
        if (result.Ok) return true;
        Store.Enqueue(new JsonObject
        {
            ["method"] = "PUT",
            ["path"] = "/api/eoschool/curriculum/homework/answer",
            ["localPath"] = local,
            ["kind"] = "doc",
        });
        _ = Task.Run(Queue.Run);
        return false;
    }

    public InkRoom JoinInk(ClassTarget target, Action<JsonObject> onMessage, Action onMissed)
    {
        var path = "/api/eoschool/curriculum/homework/ink?studentKey=" +
                   Uri.EscapeDataString(target.Student) +
                   "&planDay=" + Uri.EscapeDataString(target.Day) +
                   "&section=" + Uri.EscapeDataString(target.Section) +
                   "&sheet=" + target.Sheet;
        var room = new InkRoom(Api, path, onMessage, onMissed);
        room.Start();
        return room;
    }

    public async Task<string> PullPublishedAsync(ClassTarget target)
    {
        var result = await Api.GetQueryAsync("/api/eoschool/curriculum/homework/ink", new Dictionary<string, string>
        {
            ["studentKey"] = target.Student,
            ["planDay"] = target.Day,
            ["section"] = target.Section,
            ["sheet"] = target.Sheet.ToString(),
            ["snap"] = "1",
        });
        if (!result.Ok) return "";
        return JsonRead.Str(JsonRead.Object(result.Body), "svg");
    }

    public void SaveLocalAndQueue(string localDoc, string docBody, string method, string path, string queueLocal, string queueBody) =>
        Go(async () =>
        {
            await Task.Run(() =>
            {
                Store.WriteText(localDoc, docBody);
                Store.WriteText(queueLocal, queueBody);
                Store.Enqueue(new JsonObject
                {
                    ["method"] = method,
                    ["path"] = path,
                    ["localPath"] = queueLocal,
                    ["kind"] = "doc",
                });
            });
            Notice = "Guardado en este equipo.";
            _ = Task.Run(Queue.Run);
        });

    public void QueuePhoto(byte[] bytes, string student, string day, string section, int slot) => Go(async () =>
    {
        var local = "media/" + Guid.NewGuid().ToString("N") + ".jpg";
        await Task.Run(() =>
        {
            Store.WriteBytes(local, bytes);
            Store.Enqueue(new JsonObject
            {
                ["method"] = "POST",
                ["path"] = "/api/eoschool/curriculum/activities/photo",
                ["localPath"] = local,
                ["kind"] = "photo",
                ["studentKey"] = student,
                ["dayId"] = SheetFiles.DayId(day),
                ["sectionId"] = section,
                ["slot"] = slot.ToString(CultureInfo.InvariantCulture),
            });
        });
        Notice = "La imagen quedó en el recuadro.";
        _ = Task.Run(Queue.Run);
    });

    public void CreateKey(string label) => Go(async () =>
    {
        var body = new JsonObject { ["label"] = label }.ToJsonString();
        var created = await Api.PostJsonAsync("/api/auth/api-keys", body);
        if (created.Ok)
        {
            FreshToken = JsonRead.Str(JsonRead.Object(created.Body), "token");
            Notice = "Clave creada.";
            await PullAsync("/api/auth/api-keys", new Dictionary<string, string>(), Store.Doc("keys", "list"));
            return;
        }
        Store.WriteText("docs/keys/create.json", body);
        Store.Enqueue(new JsonObject
        {
            ["method"] = "POST",
            ["path"] = "/api/auth/api-keys",
            ["localPath"] = "docs/keys/create.json",
            ["kind"] = "doc",
        });
        FreshToken = "";
        Notice = "Sin red. La clave quedó en la cola y solo se muestra al crearla en línea.";
    });

    public async Task<string> CriteriaDocumentAsync()
    {
        var result = await Api.GetAsync("/api/eoschool/curriculum/review-criteria?grade=3er-grado");
        CriteriaText = result.Ok ? result.Body : Store.ReadText(Store.Doc("criteria", "grade")) ?? "";
        if (result.Ok) Store.WriteText(Store.Doc("criteria", "grade"), result.Body);
        return CriteriaText;
    }

    public void LoadCriteria() => Go(async () => { await CriteriaDocumentAsync(); });

    public void SaveCriteria(string json) => Go(async () =>
    {
        var result = await Api.PutJsonAsync("/api/eoschool/curriculum/review-criteria", json);
        if (result.Ok) CriteriaText = json;
        else Notice = "No se pudieron guardar los criterios.";
    });

    public void LoadClassCriteriaList() => Go(async () =>
    {
        var result = await Api.GetAsync("/api/eoschool/curriculum/review-class-criteria");
        ClassCriteriaList = result.Ok ? result.Body : "";
    });

    public async Task<string> ClassCriteriaAsync(string day, string section)
    {
        var result = await Api.GetAsync("/api/eoschool/curriculum/review-class-criteria?day=" + Uri.EscapeDataString(day) + "&section=" + Uri.EscapeDataString(section));
        return result.Ok ? result.Body : "";
    }

    public async Task SaveClassCriteriaAsync(string day, string section, IReadOnlyList<string> lines)
    {
        if (!int.TryParse(day, out var number)) return;
        var array = new JsonArray();
        foreach (var line in lines)
        {
            var clean = line.Trim();
            if (clean.Length > 0) array.Add(clean);
        }
        var body = new JsonObject { ["day"] = number, ["section"] = section, ["lines"] = array };
        var result = await Api.PutJsonAsync("/api/eoschool/curriculum/review-class-criteria", body.ToJsonString());
        Notice = result.Ok ? "Criterios guardados." : "No se pudieron guardar los criterios.";
        Touch();
    }

    public void LoadAreaAsync(string area) => Go(async () =>
    {
        AreaId = area;
        WeekTopicId = "";
        var local = Store.Doc("comparison", area);
        var remote = await Api.GetQueryAsync("/api/eoschool/curriculum/comparison", new Dictionary<string, string> { ["area"] = area });
        if (remote.Ok)
        {
            Store.WriteText(local, remote.Body);
            Comparison = CompareParse.Area(remote.Body);
            ComparisonNotice = Comparison == null ? "No se pudo cargar la comparación." : "";
        }
        else
        {
            var cached = Store.ReadText(local);
            Comparison = cached == null ? null : CompareParse.Area(cached);
            ComparisonNotice = Comparison == null ? "No se pudo cargar la comparación." : "Sin respuesta del sitio. Se muestra la copia guardada.";
        }
        if (Comparison != null) WeekTopicId = await WeekTopic.ForArea(Api, area, Comparison);
    });

    public void OpenClassCompare(string day, string section) => Go(async () =>
    {
        ClassCompareTitle = "Día " + day + " · " + Subjects.Label(section);
        var local = Store.Doc("compare_class", day + "_" + section);
        var body = await PullBodyAsync("/api/eoschool/curriculum/comparison", new Dictionary<string, string>
        {
            ["planDay"] = day,
            ["section"] = section,
        }, local);
        ClassCompare = CompareParse.ClassRow(body);
        if (ClassCompare == null) ComparisonNotice = "Sin comparación para esta clase.";
    });

    public void CloseClassCompare()
    {
        ClassCompare = null;
        Touch();
    }

    public async Task<string> DeepSeekAsync()
    {
        var result = await Api.GetAsync("/api/eoschool/curriculum/homework/deepseek-balance");
        if (!result.Ok) return "—";
        var obj = JsonRead.Object(result.Body);
        var total = JsonRead.Str(obj, "total");
        if (total.Length == 0) return "—";
        var currency = JsonRead.Str(obj, "currency");
        return currency.Length == 0 ? total : total + " " + currency;
    }

    public void ReviewPages(ClassTarget target, IReadOnlyList<byte[]> pages) => Go(async () =>
    {
        if (pages.Count == 0) return;
        _reviewStop = false;
        ReviewOpen = true;
        ReviewTitle = "Revisando la clase";
        ReviewStep = "Armando las hojas";
        ReviewDone = 0;
        ReviewTotal = pages.Count;
        Touch();
        var token = await Api.CsrfAsync();
        if (string.IsNullOrEmpty(token))
        {
            ReviewOpen = false;
            Notice = "No se pudo revisar la clase.";
            return;
        }
        using var form = new MultipartFormDataContent();
        form.Add(new StringContent(target.Student), "studentKey");
        form.Add(new StringContent(target.Day), "planDay");
        form.Add(new StringContent(target.Section), "section");
        for (var i = 0; i < pages.Count; i++)
        {
            var file = new ByteArrayContent(pages[i]);
            file.Headers.ContentType = new System.Net.Http.Headers.MediaTypeHeaderValue("image/png");
            form.Add(file, "images", "hoja-" + (i + 1) + ".png");
        }
        var posted = await Api.PostMultipartAsync("/api/eoschool/curriculum/homework/review", form);
        var id = JsonRead.Str(JsonRead.Object(posted.Body), "id");
        if (!posted.Ok || id.Length == 0)
        {
            ReviewOpen = false;
            Notice = "No se pudo revisar la clase.";
            return;
        }
        _reviewJob = id;
        await PollReviewAsync(id, region: false, key: "");
    });

    public void ReviewRegion(ClassTarget target, ActivityQuestion region, byte[] png, string key) => Go(async () =>
    {
        _reviewStop = false;
        ReviewOpen = true;
        ReviewTitle = "Revisando la pregunta";
        ReviewStep = "Preparando la pregunta";
        ReviewDone = 0;
        ReviewTotal = 1;
        Touch();
        using var form = new MultipartFormDataContent();
        form.Add(new StringContent(target.Student), "studentKey");
        form.Add(new StringContent(target.Day), "planDay");
        form.Add(new StringContent(target.Section), "section");
        form.Add(new StringContent(region.Sheet.ToString()), "page");
        form.Add(new StringContent(region.Id), "region");
        var file = new ByteArrayContent(png);
        file.Headers.ContentType = new System.Net.Http.Headers.MediaTypeHeaderValue("image/png");
        form.Add(file, "image", "pregunta.png");
        var posted = await Api.PostMultipartAsync("/api/eoschool/curriculum/homework/review-region", form);
        var id = JsonRead.Str(JsonRead.Object(posted.Body), "id");
        if (!posted.Ok || id.Length == 0)
        {
            ReviewOpen = false;
            Notice = "No se pudo revisar la pregunta.";
            return;
        }
        _reviewJob = id;
        await PollReviewAsync(id, region: true, key);
    });

    public RegionReading? LastReading { get; private set; }

    public void CancelReview() => Go(async () =>
    {
        var id = _reviewJob;
        _reviewStop = true;
        ReviewOpen = false;
        Notice = "";
        if (id.Length == 0) return;
        await Api.PostJsonAsync("/api/eoschool/curriculum/homework/review-cancel", new JsonObject { ["id"] = id }.ToJsonString());
    });

    public void PullImage(string path, IReadOnlyDictionary<string, string> query, string local) => Go(async () =>
    {
        var bytes = await Api.GetBytesAsync(path, query);
        if (bytes is { Length: > 0 })
        {
            Store.WriteBytes(local, bytes);
            Notice = "Imagen guardada.";
        }
        else Notice = "Sin red. Se muestra la copia.";
    });

    async Task PollReviewAsync(string id, bool region, string key)
    {
        while (!_reviewStop)
        {
            await Task.Delay(400);
            if (_reviewStop) break;
            var status = await Api.GetAsync("/api/eoschool/curriculum/homework/review?id=" + Uri.EscapeDataString(id));
            if (!status.Ok) continue;
            var obj = JsonRead.Object(status.Body);
            var step = JsonRead.Str(obj, "step");
            if (step.Length > 0) ReviewStep = step;
            ReviewDone = JsonRead.Int(obj, "done");
            ReviewTotal = Math.Max(1, JsonRead.Int(obj, "total", 1));
            Touch();
            switch (JsonRead.Str(obj, "status"))
            {
                case "done":
                    ReviewOpen = false;
                    if (region)
                    {
                        var correct = JsonRead.Bool(obj, "correct");
                        LastReading = new RegionReading(
                            key,
                            JsonRead.Str(obj, "prompt"),
                            JsonRead.Str(obj, "answer"),
                            correct,
                            JsonRead.Str(obj, "narration"),
                            obj?["score"] != null ? JsonRead.Int(obj, "score") : correct ? 100 : 0,
                            JsonRead.Str(obj, "image"),
                            JsonRead.Str(obj, "workflow"));
                        Notice = "Te quedó en " + LastReading.Score + " de 100";
                    }
                    else
                    {
                        var score = JsonRead.Str(obj, "score");
                        Notice = score.Length == 0 ? "La clase quedó revisada." : "Nota " + score;
                    }
                    return;
                case "error":
                    ReviewOpen = false;
                    Notice = JsonRead.Str(obj, "message");
                    if (Notice.Length == 0) Notice = "No se pudo revisar.";
                    return;
                case "cancelled":
                    ReviewOpen = false;
                    return;
            }
        }
        ReviewOpen = false;
    }

    void RefreshBase(string student, IReadOnlyList<(string Day, string Section)> pairs) => Go(async () =>
    {
        var wrote = 0;
        foreach (var (day, section) in pairs)
        {
            var remote = await Api.GetQueryAsync("/api/eoschool/curriculum/homework", new Dictionary<string, string>
            {
                ["studentKey"] = student,
                ["planDay"] = day,
                ["section"] = section,
            });
            if (!remote.Ok) continue;
            if (!SheetFiles.HasInk(Store, student, day, section))
            {
                SheetFiles.Import(Store, student, day, section, remote.Body);
                wrote += 1;
            }
            SheetFiles.KeepInks(Store, student, day, section, remote.Body);
        }
        Notice = wrote > 0 ? "PDF base actualizado." : "No se pudo actualizar el PDF base.";
    });

    async Task DownloadClassAsync(string student, string day, string section)
    {
        var remote = await Api.GetQueryAsync("/api/eoschool/curriculum/homework", new Dictionary<string, string>
        {
            ["studentKey"] = student,
            ["planDay"] = day,
            ["section"] = section,
        });
        if (!remote.Ok) return;
        if (!SheetFiles.HasInk(Store, student, day, section))
            SheetFiles.Import(Store, student, day, section, remote.Body);
        SheetFiles.KeepInks(Store, student, day, section, remote.Body);
    }

    async Task PullAsync(string path, IReadOnlyDictionary<string, string> query, string local)
    {
        var body = await PullBodyAsync(path, query, local);
        Notice = body.Length > 0 ? "Guardado en este equipo." : "Sin respuesta del sitio. Se mantiene la copia.";
    }

    async Task<string> PullBodyAsync(string path, IReadOnlyDictionary<string, string> query, string local)
    {
        var remote = query.Count == 0 ? await Api.GetAsync(path) : await Api.GetQueryAsync(path, query);
        if (remote.Ok && remote.Body.Length > 0)
        {
            Store.WriteText(local, remote.Body);
            return remote.Body;
        }
        return Store.ReadText(local) ?? "";
    }

    void ApplySession(string raw, bool offline)
    {
        var obj = JsonRead.Object(raw);
        var role = JsonRead.Str(obj, "role");
        if (role.Length == 0)
        {
            Notice = "No se pudo entrar.";
            Touch();
            return;
        }
        Store.WriteText(Store.Doc("users", "session"), raw);
        Role = role;
        Email = JsonRead.Str(obj, "email");
        SignedIn = true;
        if (offline) Notice = "Sesión guardada. Sin respuesta del sitio.";
        Touch();
    }

    static string NoteOf(HttpResult result, string fallback)
    {
        if (result.Code == 0) return "Sin respuesta del sitio.";
        var message = JsonRead.Str(JsonRead.Object(result.Body), "message");
        return message.Length == 0 ? fallback : message;
    }

    void Go(Func<Task> work)
    {
        _busy += 1;
        Touch();
        _ = RunWork(work);
    }

    async Task RunWork(Func<Task> work)
    {
        try { await work(); }
        catch (Exception ex)
        {
            Notice = "No se pudo completar.";
            ActionLog.Write("ui", ex.GetType().Name + " " + ex.Message);
        }
        finally
        {
            _busy = Math.Max(0, _busy - 1);
            Run(Touch);
        }
    }

    static void Run(Action action)
    {
        var dispatcher = Application.Current?.Dispatcher;
        if (dispatcher == null || dispatcher.CheckAccess()) action();
        else dispatcher.Invoke(action);
    }

    static string RoleLabel(string role) => role switch
    {
        "admin" => "Administrador",
        "tutor" => "Tutor",
        "student" => "Estudiante",
        "coordinator" => "Coordinador",
        _ => role,
    };
}
