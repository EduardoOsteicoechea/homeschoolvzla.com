using System.Collections.Concurrent;
using System.Net.WebSockets;
using System.Text;
using System.Text.Json.Nodes;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Media;

namespace Homeschool;

public sealed class ChatView : DockPanel, ILiveView
{
    readonly AppModel _model;
    readonly StackPanel _log = new() { Margin = new Thickness(16) };
    readonly TextBlock _status = new() { Margin = new Thickness(16, 0, 16, 12), TextWrapping = TextWrapping.Wrap };
    readonly Button _mic;
    readonly Button _send;
    readonly TextBox _draft = new()
    {
        MinHeight = 44,
        Margin = new Thickness(12, 0, 12, 8),
        Padding = new Thickness(8),
        FontSize = 16,
        TextWrapping = TextWrapping.Wrap,
        AcceptsReturn = false,
        VerticalScrollBarVisibility = ScrollBarVisibility.Auto,
    };
    readonly List<(string Role, string Text)> _history = new();
    readonly ConcurrentQueue<byte[]> _audio = new();
    readonly ScrollViewer _scroll;
    SemaphoreSlim _replies = new(1, 1);
    ClientWebSocket? _socket;
    MicPcm? _micCapture;
    CancellationTokenSource? _session;
    bool _heardPartial;
    bool _paintDraft;
    bool _dropCommit;
    bool _holdSpeech;
    string _lastCommitted = "";
    int _utterStart = -1;
    bool _listening;
    bool _sessionReady;
    int _busyStop;

    public ChatView(AppModel model, Action? close = null)
    {
        _model = model;
        _status.Text = "El texto se queda en la barra. Pulsa enviar cuando termines el párrafo.";
        _draft.AcceptsReturn = true;
        _draft.MinHeight = 72;
        _draft.TextChanged += (_, _) =>
        {
            if (!_paintDraft) _utterStart = -1;
        };
        _mic = IconButton("\uE720", "Hablar");
        _mic.Click += (_, _) => _ = Toggle();
        PaintMic(false);
        _send = IconButton("\uE724", "Enviar");
        _send.Click += (_, _) => SendDraft();
        var actions = new StackPanel
        {
            Orientation = Orientation.Horizontal,
            HorizontalAlignment = HorizontalAlignment.Right,
            Margin = new Thickness(12, 0, 12, 12),
        };
        actions.Children.Add(_mic);
        actions.Children.Add(_send);
        var head = new DockPanel { Margin = new Thickness(12, 8, 8, 8) };
        if (close != null)
        {
            var shut = Chrome.Icon("\uE8BB", "Cerrar chat", close);
            DockPanel.SetDock(shut, Dock.Right);
            head.Children.Add(shut);
        }
        head.Children.Add(new TextBlock
        {
            Text = "Chat",
            FontSize = 18,
            FontWeight = FontWeights.Bold,
            VerticalAlignment = VerticalAlignment.Center,
            Foreground = Brushes.Black,
        });
        DockPanel.SetDock(head, Dock.Top);
        DockPanel.SetDock(actions, Dock.Bottom);
        DockPanel.SetDock(_draft, Dock.Bottom);
        DockPanel.SetDock(_status, Dock.Bottom);
        Children.Add(head);
        Children.Add(actions);
        Children.Add(_draft);
        Children.Add(_status);
        _scroll = new ScrollViewer
        {
            Content = _log,
            VerticalScrollBarVisibility = ScrollBarVisibility.Auto,
            HorizontalScrollBarVisibility = ScrollBarVisibility.Disabled,
        };
        Children.Add(_scroll);
        Unloaded += (_, _) => _ = Stop();
    }

    public void Pull() { }

    async Task Toggle()
    {
        if (_listening)
        {
            await Stop();
            return;
        }
        _mic.IsEnabled = false;
        try
        {
            await Start();
        }
        catch (Exception ex)
        {
            ActionLog.Write("chat", "mic " + ex.GetType().Name);
            _status.Text = "No se pudo abrir el micrófono.";
            await Stop();
        }
        finally
        {
            _mic.IsEnabled = true;
        }
    }

    async Task Start()
    {
        var tokenResult = await _model.Api.PostJsonAsync("/api/chat/scribe-token", "{}");
        if (!tokenResult.Ok)
        {
            _status.Text = ReadMessage(tokenResult.Body, "No se pudo abrir el audio a texto.");
            return;
        }
        var token = ReadString(tokenResult.Body, "token");
        if (token.Length == 0)
        {
            _status.Text = "No se pudo abrir el audio a texto.";
            return;
        }
        _holdSpeech = false;
        _sessionReady = false;
        while (_audio.TryDequeue(out _)) { }
        _heardPartial = false;
        _session = new CancellationTokenSource();
        _socket = new ClientWebSocket();
        var url = "wss://api.elevenlabs.io/v1/speech-to-text/realtime?model_id=scribe_v3_live&audio_format=pcm_16000&commit_strategy=vad&vad_silence_threshold_secs=0.8&token=" + Uri.EscapeDataString(token);
        await _socket.ConnectAsync(new Uri(url), _session.Token);
        _micCapture = new MicPcm();
        _micCapture.Chunk += bytes => _audio.Enqueue(bytes);
        _micCapture.Start();
        _listening = true;
        PaintMic(true);
        _status.Text = "Conectando el audio a texto…";
        _ = SendAudio(_session.Token);
        _ = ReadEvents(_session.Token);
    }

    async Task Stop(bool keepTail = true)
    {
        if (Interlocked.Exchange(ref _busyStop, 1) == 1) return;
        try
        {
            _listening = false;
            PaintMic(false);
            _micCapture?.Dispose();
            _micCapture = null;
            if (!keepTail) _holdSpeech = true;
            if (keepTail && _socket?.State == WebSocketState.Open)
            {
                var commit = Encoding.UTF8.GetBytes("{\"message_type\":\"commit\"}");
                try
                {
                    await _socket.SendAsync(commit, WebSocketMessageType.Text, true, CancellationToken.None);
                    await Task.Delay(700);
                }
                catch (Exception ex)
                {
                    ActionLog.Write("chat", "commit " + ex.GetType().Name);
                }
            }
            _session?.Cancel();
            if (_socket != null && _socket.State == WebSocketState.Open)
            {
                try { await _socket.CloseAsync(WebSocketCloseStatus.NormalClosure, "", CancellationToken.None); }
                catch { /* the socket is already closing */ }
            }
            _socket?.Dispose();
            _socket = null;
            _session?.Dispose();
            _session = null;
            _sessionReady = false;
            PaintMic(false);
            if (_status.Text.StartsWith("Conectando", StringComparison.Ordinal) || _status.Text.StartsWith("Escuchando", StringComparison.Ordinal))
                _status.Text = "Listo. Pulsa Hablar para seguir.";
        }
        finally
        {
            Interlocked.Exchange(ref _busyStop, 0);
        }
    }

    async Task SendAudio(CancellationToken cancel)
    {
        var held = new Queue<byte[]>();
        try
        {
            while (!cancel.IsCancellationRequested && _socket?.State == WebSocketState.Open)
            {
                while (_audio.TryDequeue(out var chunk)) held.Enqueue(chunk);
                while (held.Count > 80) held.Dequeue();
                if (!_sessionReady || held.Count == 0)
                {
                    await Task.Delay(20, cancel);
                    continue;
                }
                var next = held.Dequeue();
                var payload = new JsonObject
                {
                    ["message_type"] = "input_audio_chunk",
                    ["audio_base_64"] = Convert.ToBase64String(next),
                    ["commit"] = false,
                    ["sample_rate"] = MicPcm.Rate,
                }.ToJsonString();
                await _socket.SendAsync(Encoding.UTF8.GetBytes(payload), WebSocketMessageType.Text, true, cancel);
            }
        }
        catch (OperationCanceledException)
        {
            /* the mic stopped */
        }
        catch (Exception ex)
        {
            ActionLog.Write("chat", "audio " + ex.GetType().Name);
        }
    }

    async Task ReadEvents(CancellationToken cancel)
    {
        var buffer = new byte[8192];
        try
        {
            while (!cancel.IsCancellationRequested && _socket?.State == WebSocketState.Open)
            {
                using var message = new MemoryStream();
                WebSocketReceiveResult result;
                do
                {
                    result = await _socket.ReceiveAsync(buffer, cancel);
                    if (result.MessageType == WebSocketMessageType.Close) return;
                    message.Write(buffer, 0, result.Count);
                }
                while (!result.EndOfMessage);
                var raw = Encoding.UTF8.GetString(message.ToArray());
                Dispatcher.Invoke(() => Handle(raw));
            }
        }
        catch (OperationCanceledException)
        {
            /* the mic stopped */
        }
        catch (Exception ex)
        {
            ActionLog.Write("chat", "read " + ex.GetType().Name);
            Dispatcher.Invoke(() => _status.Text = "No se pudo transcribir.");
        }
    }

    void Handle(string raw)
    {
        JsonObject? data;
        try { data = JsonNode.Parse(raw) as JsonObject; }
        catch { return; }
        var kind = data?["message_type"]?.GetValue<string>() ?? "";
        if (kind == "session_started")
        {
            _sessionReady = true;
            _status.Text = "Escuchando. El texto entra mientras hablas.";
            return;
        }
        if (kind == "partial_transcript")
        {
            OnPartial(data?["text"]?.GetValue<string>() ?? "");
            return;
        }
        if (kind == "committed_transcript")
        {
            OnCommitted(data?["text"]?.GetValue<string>() ?? "");
            return;
        }
        if (kind is "auth_error" or "quota_exceeded" or "error" or "input_error")
            _status.Text = "No se pudo transcribir.";
    }

    static Button IconButton(string glyph, string tip)
    {
        return new Button
        {
            Content = glyph,
            FontFamily = new FontFamily("Segoe MDL2 Assets"),
            FontSize = 16,
            Width = 40,
            Height = 40,
            Margin = new Thickness(8, 0, 0, 0),
            Padding = new Thickness(0),
            HorizontalContentAlignment = HorizontalAlignment.Center,
            VerticalContentAlignment = VerticalAlignment.Center,
            ToolTip = tip,
            Background = Brushes.White,
            Foreground = Brushes.Black,
            BorderBrush = Brushes.Black,
            BorderThickness = new Thickness(2),
            Template = Chrome.Bare,
        };
    }

    void PaintMic(bool on)
    {
        _mic.Content = on ? "\uE71A" : "\uE720";
        _mic.ToolTip = on ? "Detener" : "Hablar";
        _mic.Background = on ? new SolidColorBrush(Color.FromRgb(176, 32, 32)) : Brushes.White;
        _mic.Foreground = on ? Brushes.White : Brushes.Black;
        _mic.BorderBrush = Brushes.Black;
        _mic.BorderThickness = new Thickness(2);
    }

    void ShowDraft(string text)
    {
        _paintDraft = true;
        _draft.Text = text;
        _draft.CaretIndex = text.Length;
        _paintDraft = false;
    }

    void PlaceUtterance(string spoken, bool close)
    {
        var spokenClean = spoken.Trim();
        if (spokenClean.Length == 0) return;
        var current = _draft.Text;
        var start = _utterStart;
        if (start < 0 || start > current.Length) start = current.Length;
        var prefix = current[..start];
        if (prefix.Length > 0 && !char.IsWhiteSpace(prefix[^1])) prefix += " ";
        if (_utterStart < 0) _utterStart = prefix.Length;
        ShowDraft(prefix + spokenClean);
        if (close) _utterStart = -1;
    }

    void SendDraft()
    {
        var clean = _draft.Text.Trim();
        if (_listening)
        {
            _holdSpeech = true;
            _ = Stop(false);
        }
        if (clean.Length == 0) return;
        if (_utterStart >= 0) _dropCommit = true;
        _utterStart = -1;
        _heardPartial = false;
        _lastCommitted = clean;
        ShowDraft("");
        AddBubble("user", clean);
        _ = Reply(clean);
    }

    void OnPartial(string text)
    {
        if (_holdSpeech) return;
        var clean = text.Trim();
        if (clean.Length == 0) return;
        _heardPartial = true;
        PlaceUtterance(clean, false);
    }

    void OnCommitted(string text)
    {
        if (_holdSpeech) return;
        var clean = text.Trim();
        if (clean.Length == 0) return;
        if (_dropCommit)
        {
            _dropCommit = false;
            _utterStart = -1;
            _heardPartial = false;
            return;
        }
        if (!_heardPartial && _lastCommitted == clean) return;
        _heardPartial = false;
        _lastCommitted = clean;
        PlaceUtterance(clean, true);
    }

    async Task Reply(string userText)
    {
        var pending = AddBubble("assistant", "…");
        await _replies.WaitAsync();
        try
        {
            _history.Add(("user", userText));
            var messages = new JsonArray();
            foreach (var turn in _history.TakeLast(16))
            {
                messages.Add(new JsonObject { ["role"] = turn.Role, ["content"] = turn.Text });
            }
            var result = await _model.Api.PostJsonAsync("/api/chat", new JsonObject { ["messages"] = messages }.ToJsonString());
            if (!result.Ok)
            {
                pending.Text = ReadMessage(result.Body, "No se pudo responder.");
                return;
            }
            var reply = ReadString(result.Body, "text").Trim();
            if (reply.Length == 0)
            {
                pending.Text = "No se pudo responder.";
                return;
            }
            _history.Add(("assistant", reply));
            PaintFormatted(pending, reply);
            _scroll.ScrollToEnd();
        }
        catch (Exception ex)
        {
            ActionLog.Write("chat", "reply " + ex.GetType().Name);
            pending.Text = "No se pudo responder.";
        }
        finally
        {
            _replies.Release();
        }
    }

    TextBlock AddBubble(string role, string text)
    {
        var user = role == "user";
        var block = new TextBlock
        {
            Text = text,
            TextWrapping = TextWrapping.Wrap,
            Foreground = user ? Brushes.White : Brushes.Black,
        };
        var bubble = new Border
        {
            Background = user ? new SolidColorBrush(Color.FromRgb(27, 25, 22)) : Brushes.White,
            BorderBrush = Brushes.Gray,
            BorderThickness = new Thickness(1),
            CornerRadius = new CornerRadius(4),
            Padding = new Thickness(12),
            Margin = new Thickness(0, 0, 0, 8),
            HorizontalAlignment = user ? HorizontalAlignment.Right : HorizontalAlignment.Left,
            MaxWidth = 640,
            Child = block,
        };
        _log.Children.Add(bubble);
        _scroll.ScrollToEnd();
        return block;
    }

    static void PaintFormatted(TextBlock block, string text)
    {
        block.Inlines.Clear();
        var parts = text.Replace("\r\n", "\n").Split("\n\n");
        for (var i = 0; i < parts.Length; i++)
        {
            if (i > 0) block.Inlines.Add(new System.Windows.Documents.LineBreak());
            var lines = parts[i].Split('\n');
            for (var line = 0; line < lines.Length; line++)
            {
                if (line > 0) block.Inlines.Add(new System.Windows.Documents.LineBreak());
                var bits = lines[line].Split("**");
                for (var bit = 0; bit < bits.Length; bit++)
                {
                    var run = new System.Windows.Documents.Run(bits[bit])
                    {
                        FontWeight = bit % 2 == 1 ? FontWeights.Bold : FontWeights.Normal,
                    };
                    block.Inlines.Add(run);
                }
            }
        }
    }

    static string ReadString(string json, string name)
    {
        try
        {
            return JsonNode.Parse(json)?[name]?.GetValue<string>() ?? "";
        }
        catch
        {
            return "";
        }
    }

    static string ReadMessage(string json, string fallback)
    {
        var message = ReadString(json, "message").Trim();
        return message.Length == 0 ? fallback : message;
    }
}
