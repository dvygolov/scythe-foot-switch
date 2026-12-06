using System.Globalization;
using ScytheFootswitch.Core;

namespace ScytheFootswitch.Core.Protocol;

public static class KeyMap
{
    private static readonly Dictionary<string, byte> NameToCode =
        new(StringComparer.OrdinalIgnoreCase);
    private static readonly Dictionary<byte, string> CodeToName = [];
    private static readonly List<string> Names = [];

    static KeyMap()
    {
        for (var index = 0; index < 26; index++)
        {
            Add(((char)('a' + index)).ToString(), (byte)(0x04 + index));
        }

        for (var index = 1; index <= 9; index++)
        {
            Add(index.ToString(CultureInfo.InvariantCulture), (byte)(0x1D + index));
        }

        Add("0", 0x27);
        Add("enter", 0x28, "return");
        Add("esc", 0x29, "escape");
        Add("backspace", 0x2A);
        Add("tab", 0x2B);
        Add("space", 0x2C);
        Add("minus", 0x2D, "-");
        Add("equal", 0x2E, "=");
        Add("leftbracket", 0x2F, "[");
        Add("rightbracket", 0x30, "]");
        Add("backslash", 0x31, "\\");
        Add("semicolon", 0x33, ";");
        Add("quote", 0x34, "'");
        Add("grave", 0x35, "`");
        Add("comma", 0x36, ",");
        Add("period", 0x37, ".");
        Add("slash", 0x38, "/");
        Add("capslock", 0x39);

        for (var index = 1; index <= 12; index++)
        {
            Add($"f{index}", (byte)(0x39 + index));
        }

        Add("printscreen", 0x46);
        Add("scrolllock", 0x47);
        Add("pause", 0x48);
        Add("insert", 0x49);
        Add("home", 0x4A);
        Add("pageup", 0x4B, "pgup");
        Add("delete", 0x4C, "del");
        Add("end", 0x4D);
        Add("pagedown", 0x4E, "pgdown");
        Add("right", 0x4F);
        Add("left", 0x50);
        Add("down", 0x51);
        Add("up", 0x52);
        Add("numlock", 0x53);
        Add("numpad_divide", 0x54);
        Add("numpad_multiply", 0x55);
        Add("numpad_subtract", 0x56);
        Add("numpad_add", 0x57);
        Add("numpad_enter", 0x58);
        Add("numpad_1", 0x59);
        Add("numpad_2", 0x5A);
        Add("numpad_3", 0x5B);
        Add("numpad_4", 0x5C);
        Add("numpad_5", 0x5D);
        Add("numpad_6", 0x5E);
        Add("numpad_7", 0x5F);
        Add("numpad_8", 0x60);
        Add("numpad_9", 0x61);
        Add("numpad_0", 0x62);
        Add("numpad_decimal", 0x63);
        Add("application", 0x65, "menu");
        Add("power", 0x66);
        Add("numpad_equal", 0x67);

    }

    public static IReadOnlyList<string> CanonicalNames => Names;

    public static IReadOnlyList<byte> ParseMany(IEnumerable<string> names)
    {
        var codes = names.Select(Parse).ToList();
        if (codes.Count is < 1 or > 5)
        {
            throw new ArgumentException("--keyは1～5回指定してください。");
        }

        return codes;
    }

    public static byte Parse(string name)
    {
        if (NameToCode.TryGetValue(name, out var code))
        {
            return code;
        }

        throw new ArgumentException($"未対応のキー名です: {name}。`footswitchctl keys`で一覧を確認してください。");
    }

    public static string GetName(byte code) =>
        CodeToName.TryGetValue(code, out var name) ? name : $"0x{code:X2}";

    private static void Add(string canonicalName, byte code, params string[] aliases)
    {
        NameToCode[canonicalName] = code;
        CodeToName.TryAdd(code, canonicalName);
        Names.Add(canonicalName);
        foreach (var alias in aliases)
        {
            NameToCode[alias] = code;
        }
    }
}

public static class ModifierCodec
{
    private static readonly Dictionary<string, byte> Values = new(StringComparer.OrdinalIgnoreCase)
    {
        ["ctrl"] = 0x01,
        ["shift"] = 0x02,
        ["alt"] = 0x04,
        ["win"] = 0x08,
        ["rctrl"] = 0x10,
        ["rshift"] = 0x20,
        ["ralt"] = 0x40,
        ["rwin"] = 0x80,
    };

    public static byte ParseMany(IEnumerable<string> names)
    {
        byte result = 0;
        foreach (var name in names)
        {
            if (!Values.TryGetValue(name, out var value))
            {
                throw new ArgumentException($"未対応の修飾キーです: {name}");
            }

            result |= value;
        }

        return result;
    }

    public static IEnumerable<string> GetNames(byte mask)
    {
        foreach (var (name, value) in Values)
        {
            if ((mask & value) != 0)
            {
                yield return name;
            }
        }
    }
}

public static class MouseButtonCodec
{
    public static MouseButton Parse(string name) =>
        name.ToLowerInvariant() switch
        {
            "left" or "mouse_left" => MouseButton.Left,
            "right" or "mouse_right" => MouseButton.Right,
            "middle" or "mouse_middle" => MouseButton.Middle,
            "double" or "mouse_double" => MouseButton.Double,
            _ => throw new ArgumentException($"未対応のマウス設定です: {name}"),
        };

    public static byte ToProtocolCode(MouseButton button) =>
        button switch
        {
            MouseButton.Left => 0x81,
            MouseButton.Right => 0x82,
            MouseButton.Middle => 0x84,
            MouseButton.Double => 0x80,
            _ => throw new ArgumentOutOfRangeException(nameof(button)),
        };

    public static MouseButton FromProtocolCode(byte code) =>
        code switch
        {
            0x81 => MouseButton.Left,
            0x82 => MouseButton.Right,
            0x84 => MouseButton.Middle,
            0x80 => MouseButton.Double,
            _ => throw new ArgumentOutOfRangeException(nameof(code), $"不明なマウスコードです: 0x{code:X2}"),
        };
}
