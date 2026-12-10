using System.Windows;
using System.Windows.Controls;
using System.Windows.Media;

namespace Homeschool;

public interface ILiveView
{
    void Pull();
}

public static class Chrome
{
    public const double Rail = 72;

    public static Button Icon(string glyph, string tip, Action click, bool on = false, Brush? color = null)
    {
        var button = new Button
        {
            Content = new TextBlock
            {
                Text = glyph,
                FontFamily = new FontFamily("Segoe MDL2 Assets"),
                FontSize = 16,
                HorizontalAlignment = HorizontalAlignment.Center,
                VerticalAlignment = VerticalAlignment.Center,
                Foreground = color ?? Brushes.Black,
            },
            Width = 40,
            Height = 40,
            Margin = new Thickness(0, 4, 0, 0),
            ToolTip = tip,
            Background = on ? new SolidColorBrush(Color.FromRgb(232, 224, 208)) : Brushes.Transparent,
            BorderBrush = Brushes.Transparent,
            Padding = new Thickness(0),
        };
        button.Click += (_, _) => click();
        return button;
    }

    public static Button Word(string text, Action click, bool enabled = true)
    {
        var button = new Button
        {
            Content = text,
            Height = 40,
            Margin = new Thickness(0, 4, 0, 0),
            Padding = new Thickness(12, 0, 12, 0),
            HorizontalAlignment = HorizontalAlignment.Left,
            IsEnabled = enabled,
        };
        button.Click += (_, _) => click();
        return button;
    }

    public static TextBox Box(string label, string value = "")
    {
        var box = new TextBox
        {
            Text = value,
            Height = 40,
            Margin = new Thickness(0, 4, 0, 0),
            Tag = label,
            ToolTip = label,
        };
        return box;
    }

    public static TextBlock Note(string text) => new()
    {
        Text = text,
        TextWrapping = TextWrapping.Wrap,
        Margin = new Thickness(0, 8, 0, 0),
    };

    public static Border Card(string title, string body)
    {
        var stack = new StackPanel();
        stack.Children.Add(new TextBlock { Text = title, FontWeight = FontWeights.Bold });
        if (body.Length > 0)
            stack.Children.Add(new TextBlock { Text = body, TextWrapping = TextWrapping.Wrap, Margin = new Thickness(0, 4, 0, 0) });
        return new Border
        {
            Child = stack,
            BorderBrush = new SolidColorBrush(Color.FromRgb(200, 194, 180)),
            BorderThickness = new Thickness(1),
            Padding = new Thickness(12),
            Margin = new Thickness(0, 8, 0, 0),
        };
    }

    public static StackPanel Bar() => new()
    {
        Width = Rail,
        Background = Brushes.White,
    };

    public static ScrollViewer Side(UIElement child) => new()
    {
        Content = child,
        VerticalScrollBarVisibility = ScrollBarVisibility.Auto,
        HorizontalScrollBarVisibility = ScrollBarVisibility.Disabled,
    };
}
