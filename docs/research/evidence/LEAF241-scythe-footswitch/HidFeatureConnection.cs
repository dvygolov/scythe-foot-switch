using System.ComponentModel;
using System.Runtime.InteropServices;
using Microsoft.Win32.SafeHandles;
using ScytheFootswitch.Core.Protocol;

namespace ScytheFootswitch.Core.Hid;

internal sealed class HidFeatureConnection : IFeatureTransport
{
    private readonly SafeFileHandle _handle;
    private bool _disposed;

    private HidFeatureConnection(SafeFileHandle handle)
    {
        _handle = handle;
    }

    public static HidFeatureConnection Open(HidDeviceInfo info)
    {
        var handle = HidEnumerator.OpenHandle(
            info.Path,
            HidNative.GenericRead | HidNative.GenericWrite);
        if (handle.IsInvalid)
        {
            var error = Marshal.GetLastWin32Error();
            handle.Dispose();
            throw new Win32Exception(error);
        }

        return new HidFeatureConnection(handle);
    }

    public void SetFeature(byte[] report)
    {
        ObjectDisposedException.ThrowIf(_disposed, this);
        if (!HidNative.HidD_SetFeature(_handle, report, report.Length))
        {
            throw new Win32Exception(
                Marshal.GetLastWin32Error(),
                $"Feature Reportの送信に失敗しました: {Convert.ToHexString(report)}");
        }
    }

    public byte[] GetFeature(byte reportId, int reportLength)
    {
        ObjectDisposedException.ThrowIf(_disposed, this);
        var report = new byte[reportLength];
        report[0] = reportId;
        if (!HidNative.HidD_GetFeature(_handle, report, report.Length))
        {
            throw new Win32Exception(
                Marshal.GetLastWin32Error(),
                $"Feature Report 0x{reportId:X2} の受信に失敗しました。");
        }

        return report;
    }

    public void Dispose()
    {
        if (_disposed)
        {
            return;
        }

        _handle.Dispose();
        _disposed = true;
    }
}
