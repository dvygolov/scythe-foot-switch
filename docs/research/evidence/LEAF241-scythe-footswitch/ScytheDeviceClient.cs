using System.ComponentModel;
using ScytheFootswitch.Core.Hid;
using ScytheFootswitch.Core.Protocol;

namespace ScytheFootswitch.Core.Services;

public sealed class ScytheDeviceClient : IDisposable
{
    public const ushort VendorId = 0x0426;
    public const ushort ProductId = 0x3011;
    public const int PedalCount = 2;

    private readonly HidFeatureConnection _connection;
    private readonly ScytheProtocol _protocol;
    private bool _disposed;

    private ScytheDeviceClient(HidDeviceInfo info, HidFeatureConnection connection)
    {
        Info = info;
        _connection = connection;
        _protocol = new ScytheProtocol(connection);
    }

    public HidDeviceInfo Info { get; }

    public static IReadOnlyList<HidDeviceInfo> EnumerateInterfaces() =>
        HidEnumerator.Enumerate()
            .Where(device => device.VendorId == VendorId && device.ProductId == ProductId)
            .ToList();

    public static ScytheDeviceClient Open()
    {
        var devices = EnumerateInterfaces();
        if (devices.Count == 0)
        {
            throw new DeviceNotFoundException(
                "Scythe USB Foot Switch (VID_0426&PID_3011) が見つかりません。");
        }

        var candidates = HidDeviceSelector.RankConfigurationDevices(devices).ToList();
        if (candidates.Count == 0)
        {
            throw new DeviceNotFoundException(
                "デバイスは見つかりましたが、Feature Reportを持つ設定用HIDがありません。");
        }

        var errors = new List<string>();
        foreach (var candidate in candidates)
        {
            try
            {
                return new ScytheDeviceClient(candidate, HidFeatureConnection.Open(candidate));
            }
            catch (Win32Exception ex)
            {
                errors.Add($"{candidate.InterfaceName}: {ex.Message}");
            }
        }

        throw new InvalidOperationException(
            "設定用HIDを開けませんでした。" + Environment.NewLine +
            string.Join(Environment.NewLine, errors));
    }

    public IReadOnlyList<PedalAssignment> ReadAssignments()
    {
        ObjectDisposedException.ThrowIf(_disposed, this);
        return _protocol.ReadAssignments(PedalCount);
    }

    public void WriteAssignments(IReadOnlyList<PedalAssignment> assignments)
    {
        ObjectDisposedException.ThrowIf(_disposed, this);
        _protocol.WriteAssignments(assignments);
    }

    public void Dispose()
    {
        if (_disposed)
        {
            return;
        }

        _connection.Dispose();
        _disposed = true;
    }
}
