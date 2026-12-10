using System.Windows;

namespace Homeschool;

public partial class App : Application
{
    protected override void OnStartup(StartupEventArgs e)
    {
        base.OnStartup(e);
        DispatcherUnhandledException += (_, args) =>
        {
            ActionLog.Crash(args.Exception);
            args.Handled = true;
        };
        TaskScheduler.UnobservedTaskException += (_, args) =>
        {
            ActionLog.Crash(args.Exception);
            args.SetObserved();
        };
        var model = new AppModel();
        model.RestoreLocal();
        var window = new MainWindow(model);
        MainWindow = window;
        window.Show();
        _ = model.RestoreOnlineAsync();
    }
}
