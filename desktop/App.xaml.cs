using System.Windows;

namespace Homeschool;

public partial class App : Application
{
    protected override void OnStartup(StartupEventArgs e)
    {
        base.OnStartup(e);
        var model = new AppModel();
        var window = new MainWindow(model);
        MainWindow = window;
        window.Show();
        _ = model.RestoreAsync();
    }
}
