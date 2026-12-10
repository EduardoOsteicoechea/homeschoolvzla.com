using Windows.Media.Capture;
using Windows.Media.MediaProperties;
using Windows.Storage;

namespace Homeschool;

public static class CameraGrab
{
    public static async Task<byte[]?> TakeJpegAsync()
    {
        var capture = new MediaCapture();
        await capture.InitializeAsync(new MediaCaptureInitializationSettings
        {
            StreamingCaptureMode = StreamingCaptureMode.Video,
        });
        try
        {
            var folder = await StorageFolder.GetFolderFromPathAsync(Path.GetTempPath());
            var file = await folder.CreateFileAsync("hs-" + Guid.NewGuid().ToString("N") + ".jpg", CreationCollisionOption.GenerateUniqueName);
            await capture.CapturePhotoToStorageFileAsync(ImageEncodingProperties.CreateJpeg(), file);
            return await File.ReadAllBytesAsync(file.Path);
        }
        finally
        {
            capture.Dispose();
        }
    }
}
