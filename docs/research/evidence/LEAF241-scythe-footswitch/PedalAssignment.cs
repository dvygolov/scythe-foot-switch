using System.Text.Json.Serialization;
using ScytheFootswitch.Core.Protocol;

namespace ScytheFootswitch.Core;

public enum AssignmentKind
{
    Undefined,
    Keyboard,
    Mouse,
}

public enum MouseButton
{
    Left,
    Right,
    Middle,
    Double,
}

public sealed record PedalAssignment
{
    public required int Pedal { get; init; }
    public required AssignmentKind Kind { get; init; }
    public byte ModifierMask { get; init; }
    public List<byte> KeyCodes { get; init; } = [];
    public MouseButton? MouseButton { get; init; }
    public string RawReport { get; init; } = string.Empty;

    [JsonIgnore]
    public string DisplayName => Kind switch
    {
        AssignmentKind.Undefined => "未設定",
        AssignmentKind.Mouse => $"mouse_{MouseButton?.ToString().ToLowerInvariant()}",
        AssignmentKind.Keyboard => FormatKeyboard(),
        _ => "不明",
    };

    public static PedalAssignment CreateKeyboard(int pedal, byte modifierMask, IReadOnlyList<byte> keyCodes)
    {
        if (keyCodes.Count is < 1 or > 5)
        {
            throw new ArgumentException("キーボード設定には1～5個のキーが必要です。");
        }

        return new PedalAssignment
        {
            Pedal = pedal,
            Kind = AssignmentKind.Keyboard,
            ModifierMask = modifierMask,
            KeyCodes = [.. keyCodes],
        };
    }

    public static PedalAssignment CreateMouse(int pedal, MouseButton button) =>
        new()
        {
            Pedal = pedal,
            Kind = AssignmentKind.Mouse,
            MouseButton = button,
        };

    private string FormatKeyboard()
    {
        var names = new List<string>();
        names.AddRange(ModifierCodec.GetNames(ModifierMask));
        names.AddRange(KeyCodes.Select(KeyMap.GetName));
        return names.Count == 0 ? "未設定" : string.Join("+", names);
    }
}

public sealed record BackupDocument
{
    public int FormatVersion { get; init; }
    public DateTimeOffset CreatedAt { get; init; }
    public BackupDevice Device { get; init; } = new();
    public List<PedalAssignment> Assignments { get; init; } = [];
}

public sealed record BackupDevice
{
    public ushort VendorId { get; init; }
    public ushort ProductId { get; init; }
    public ushort VersionNumber { get; init; }
}

public sealed class DeviceNotFoundException(string message) : Exception(message);
