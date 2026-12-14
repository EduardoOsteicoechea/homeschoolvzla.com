using System.Windows;
using System.Windows.Controls;
using System.Windows.Media;

namespace Homeschool;

public sealed class ProgramaView : DockPanel, ILiveView
{
    readonly AppModel _model;
    readonly StackPanel _body = new();
    string _area = "";
    string _topic = "";
    string _query = "";
    bool _manual;

    public ProgramaView(AppModel model)
    {
        _model = model;
        var rail = Chrome.Bar();
        DockPanel.SetDock(rail, Dock.Left);
        rail.Children.Add(Chrome.Word("3.er", () => { }));
        foreach (var (id, label) in new[] { ("len", "Lenguaje"), ("mat", "Matemáticas"), ("cie", "Ciencias"), ("ide", "Identidad") })
        {
            var area = id;
            rail.Children.Add(Chrome.Icon(id == "mat" ? "\uE8EF" : "\uE8A5", label, () => model.LoadAreaAsync(area), model.AreaId == area));
        }
        Children.Add(rail);
        Children.Add(new ScrollViewer { Content = _body });
        Pull();
    }

    public void Pull()
    {
        _body.Children.Clear();
        _body.Margin = new Thickness(12);
        var search = Chrome.Box("Buscar", _query);
        search.TextChanged += (_, _) => { _query = search.Text; PaintRows(); };
        _body.Children.Add(search);
        if (_model.ComparisonNotice.Length > 0) _body.Children.Add(Chrome.Note(_model.ComparisonNotice));
        var topics = new StackPanel { Orientation = Orientation.Horizontal };
        var groups = _model.Comparison?.Groups ?? Array.Empty<CompareGroup>();
        if (_area != _model.AreaId)
        {
            _area = _model.AreaId;
            _manual = false;
            _topic = "";
        }
        if (!_manual && _model.WeekTopicId.Length > 0) _topic = _model.WeekTopicId;
        if (_topic.Length == 0 || groups.All(item => item.Id != _topic)) _topic = groups.FirstOrDefault()?.Id ?? "";
        Button? chosen = null;
        foreach (var group in groups)
        {
            var id = group.Id;
            var on = id == _topic;
            var button = Chrome.Word(group.Title.Length == 0 ? id : group.Title, () =>
            {
                _manual = true;
                _topic = id;
                Pull();
            }, on: on);
            if (on) chosen = button;
            topics.Children.Add(button);
        }
        if (chosen != null)
        {
            var button = chosen;
            button.Dispatcher.BeginInvoke(new Action(() => button.BringIntoView()));
        }
        _body.Children.Add(new ScrollViewer
        {
            HorizontalScrollBarVisibility = ScrollBarVisibility.Auto,
            VerticalScrollBarVisibility = ScrollBarVisibility.Disabled,
            Content = topics,
        });
        _body.Children.Add(new StackPanel { Name = "rows" });
        PaintRows();
    }

    void PaintRows()
    {
        var host = _body.Children.OfType<StackPanel>().LastOrDefault();
        if (host == null) return;
        host.Children.Clear();
        var group = _model.Comparison?.Groups.FirstOrDefault(item => item.Id == _topic) ?? _model.Comparison?.Groups.FirstOrDefault();
        if (group == null) return;
        var needle = _query.Trim();
        foreach (var row in group.Rows)
        {
            if (needle.Length > 0 && !row.Learning.Contains(needle, StringComparison.OrdinalIgnoreCase) && row.Places.All(place => !place.Text.Contains(needle, StringComparison.OrdinalIgnoreCase)))
                continue;
            host.Children.Add(new TextBlock { Text = row.Code + " " + row.Learning, FontWeight = FontWeights.Bold, Margin = new Thickness(0, 12, 0, 4), TextWrapping = TextWrapping.Wrap });
            var line = new StackPanel { Orientation = Orientation.Horizontal };
            foreach (var place in row.Places)
            {
                line.Children.Add(new Border
                {
                    Width = 240,
                    Margin = new Thickness(0, 0, 8, 0),
                    Padding = new Thickness(8),
                    BorderBrush = place.Best ? Brushes.Black : Brushes.Gray,
                    BorderThickness = new Thickness(place.Best ? 2 : 1),
                    Child = new TextBlock
                    {
                        Text = place.Title + "\n" + new string('★', Math.Clamp(place.Stars, 0, 5)) + " " + place.Fit + "\n" + place.Text,
                        TextWrapping = TextWrapping.Wrap,
                    },
                });
            }
            if (row.Lesson is { } lesson)
            {
                line.Children.Add(Chrome.ComparisonLesson(lesson, () =>
                {
                    if (_model.StudentKey.Length == 0)
                    {
                        _model.Notice = "Elige un alumno en Clases.";
                        _model.Touch();
                        return;
                    }
                    _model.OpenClass(_model.StudentKey, lesson.PlanDay.ToString(), lesson.Section, 1);
                }));
            }
            host.Children.Add(new ScrollViewer
            {
                HorizontalScrollBarVisibility = ScrollBarVisibility.Auto,
                VerticalScrollBarVisibility = ScrollBarVisibility.Disabled,
                Content = line,
                Margin = new Thickness(0, 0, 0, 8),
            });
        }
    }
}
