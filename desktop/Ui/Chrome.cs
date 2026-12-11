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
            Content = glyph,
            FontFamily = new FontFamily("Segoe MDL2 Assets"),
            FontSize = 16,
            FontWeight = on ? FontWeights.Bold : FontWeights.Normal,
            Width = 40,
            Height = 40,
            Margin = new Thickness(0, 4, 0, 0),
            Padding = new Thickness(0),
            HorizontalAlignment = HorizontalAlignment.Center,
            ToolTip = tip,
        };
        if (color != null) button.Foreground = color;
        button.Click += (_, _) => click();
        return button;
    }

    public static Button Word(string text, Action click, bool enabled = true)
    {
        var button = new Button
        {
            Content = text,
            MinHeight = 32,
            Margin = new Thickness(0, 4, 4, 0),
            Padding = new Thickness(8, 2, 8, 2),
            HorizontalAlignment = HorizontalAlignment.Left,
            IsEnabled = enabled,
        };
        button.Click += (_, _) => click();
        return button;
    }

    public static Button Primary(string text, Action click)
    {
        var button = Word(text, click);
        button.MinHeight = 32;
        button.HorizontalAlignment = HorizontalAlignment.Stretch;
        button.HorizontalContentAlignment = HorizontalAlignment.Center;
        button.Margin = new Thickness(0, 12, 0, 0);
        return button;
    }

    public static TextBox Box(string label, string value = "")
    {
        return new TextBox
        {
            Text = value,
            MinHeight = 28,
            Margin = new Thickness(0, 4, 0, 0),
            Tag = label,
            ToolTip = label,
        };
    }

    public static PasswordBox Secret()
    {
        return new PasswordBox { MinHeight = 28, Margin = new Thickness(0, 4, 0, 0) };
    }

    public static TextBlock Note(string text) => new()
    {
        Text = text,
        TextWrapping = TextWrapping.Wrap,
        Margin = new Thickness(0, 12, 0, 0),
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
            BorderBrush = Brushes.Gray,
            BorderThickness = new Thickness(1),
            Padding = new Thickness(12),
            Margin = new Thickness(0, 8, 0, 0),
        };
    }

    public static StackPanel Bar() => new() { Width = Rail };

    public static ScrollViewer Side(UIElement child) => new()
    {
        Content = child,
        VerticalScrollBarVisibility = ScrollBarVisibility.Auto,
        HorizontalScrollBarVisibility = ScrollBarVisibility.Disabled,
    };
}
