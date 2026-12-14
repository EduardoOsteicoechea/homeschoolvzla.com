using System.Runtime.InteropServices;

namespace Homeschool;

sealed class MicPcm : IDisposable
{
    public const int Rate = 16000;
    const int BufferBytes = Rate * 2 / 10;
    const int BufferCount = 4;

    public event Action<byte[]>? Chunk;

    readonly WaveCallback _callback;
    readonly IntPtr[] _headers = new IntPtr[BufferCount];
    readonly IntPtr[] _buffers = new IntPtr[BufferCount];
    IntPtr _handle;
    bool _open;

    public MicPcm()
    {
        _callback = OnWave;
    }

    public void Start()
    {
        var format = new WaveFormat
        {
            FormatTag = 1,
            Channels = 1,
            SamplesPerSec = Rate,
            BitsPerSample = 16,
            BlockAlign = 2,
            AvgBytesPerSec = Rate * 2,
        };
        var code = waveInOpen(out _handle, uint.MaxValue, ref format, _callback, IntPtr.Zero, 0x00030000);
        if (code != 0) throw new InvalidOperationException("mic");
        _open = true;
        var headerSize = Marshal.SizeOf<WaveHeader>();
        for (var i = 0; i < BufferCount; i++)
        {
            _buffers[i] = Marshal.AllocHGlobal(BufferBytes);
            var header = new WaveHeader { Data = _buffers[i], BufferLength = BufferBytes };
            _headers[i] = Marshal.AllocHGlobal(headerSize);
            Marshal.StructureToPtr(header, _headers[i], false);
            waveInPrepareHeader(_handle, _headers[i], headerSize);
            waveInAddBuffer(_handle, _headers[i], headerSize);
        }
        waveInStart(_handle);
    }

    void OnWave(IntPtr handle, uint msg, IntPtr instance, IntPtr headerPtr, IntPtr reserved)
    {
        if (msg != 0x3C0 || headerPtr == IntPtr.Zero) return;
        var header = Marshal.PtrToStructure<WaveHeader>(headerPtr);
        if (header.BytesRecorded > 0 && header.Data != IntPtr.Zero)
        {
            var bytes = new byte[header.BytesRecorded];
            Marshal.Copy(header.Data, bytes, 0, bytes.Length);
            Chunk?.Invoke(bytes);
        }
        if (_open) waveInAddBuffer(handle, headerPtr, Marshal.SizeOf<WaveHeader>());
    }

    public void Dispose()
    {
        _open = false;
        if (_handle == IntPtr.Zero) return;
        waveInStop(_handle);
        waveInReset(_handle);
        var headerSize = Marshal.SizeOf<WaveHeader>();
        for (var i = 0; i < BufferCount; i++)
        {
            if (_headers[i] != IntPtr.Zero)
            {
                waveInUnprepareHeader(_handle, _headers[i], headerSize);
                Marshal.FreeHGlobal(_headers[i]);
                _headers[i] = IntPtr.Zero;
            }
            if (_buffers[i] != IntPtr.Zero)
            {
                Marshal.FreeHGlobal(_buffers[i]);
                _buffers[i] = IntPtr.Zero;
            }
        }
        waveInClose(_handle);
        _handle = IntPtr.Zero;
    }

    [UnmanagedFunctionPointer(CallingConvention.StdCall)]
    delegate void WaveCallback(IntPtr handle, uint msg, IntPtr instance, IntPtr header, IntPtr reserved);

    [StructLayout(LayoutKind.Sequential)]
    struct WaveFormat
    {
        public ushort FormatTag;
        public ushort Channels;
        public uint SamplesPerSec;
        public uint AvgBytesPerSec;
        public ushort BlockAlign;
        public ushort BitsPerSample;
        public ushort Size;
    }

    [StructLayout(LayoutKind.Sequential)]
    struct WaveHeader
    {
        public IntPtr Data;
        public uint BufferLength;
        public uint BytesRecorded;
        public IntPtr User;
        public uint Flags;
        public uint Loops;
        public IntPtr Next;
        public IntPtr Reserved;
    }

    [DllImport("winmm.dll")]
    static extern int waveInOpen(out IntPtr handle, uint device, ref WaveFormat format, WaveCallback callback, IntPtr instance, uint flags);

    [DllImport("winmm.dll")]
    static extern int waveInPrepareHeader(IntPtr handle, IntPtr header, int size);

    [DllImport("winmm.dll")]
    static extern int waveInUnprepareHeader(IntPtr handle, IntPtr header, int size);

    [DllImport("winmm.dll")]
    static extern int waveInAddBuffer(IntPtr handle, IntPtr header, int size);

    [DllImport("winmm.dll")]
    static extern int waveInStart(IntPtr handle);

    [DllImport("winmm.dll")]
    static extern int waveInStop(IntPtr handle);

    [DllImport("winmm.dll")]
    static extern int waveInReset(IntPtr handle);

    [DllImport("winmm.dll")]
    static extern int waveInClose(IntPtr handle);
}
