using ScytheFootswitch.Core;

namespace ScytheFootswitch.Core.Protocol;

internal interface IFeatureTransport : IDisposable
{
    void SetFeature(byte[] report);
    byte[] GetFeature(byte reportId, int reportLength);
}

internal sealed class ScytheProtocol
{
    internal const byte ReportId = 0x06;
    internal const int ReportLength = 8;

    private static readonly int[] KeyPositions = [6, 7, 9, 10, 11];
    private static readonly byte[] KeyTemplate =
        [0x06, 0x00, 0x08, 0x01, 0x00, 0x00, 0x00, 0x00, 0x06, 0x00, 0x00, 0x00, 0xFF];
    private static readonly byte[] MouseTemplate =
        [0x06, 0x00, 0x08, 0x04, 0x00, 0x00, 0x00, 0x00, 0x06, 0x00, 0x00, 0xFF];
    private static readonly byte[] EndReport =
        [0x06, 0xAA, 0xFF, 0xFF, 0x00, 0x00, 0x00, 0x00];

    private readonly IFeatureTransport _transport;
    private readonly TimeSpan _writeDelay;

    public ScytheProtocol(IFeatureTransport transport, TimeSpan? writeDelay = null)
    {
        _transport = transport;
        _writeDelay = writeDelay ?? TimeSpan.FromMilliseconds(200);
    }

    public List<PedalAssignment> ReadAssignments(int pedalCount)
    {
        var result = new List<PedalAssignment>(pedalCount);
        for (var pedal = 1; pedal <= pedalCount; pedal++)
        {
            var query = new byte[ReportLength];
            query[0] = ReportId;
            query[1] = 0xBB;
            query[2] = checked((byte)pedal);
            _transport.SetFeature(query);
            var response = _transport.GetFeature(ReportId, ReportLength);
            result.Add(DecodeAssignment(pedal, response));
        }

        return result;
    }

    public void WriteAssignments(IEnumerable<PedalAssignment> assignments)
    {
        var byPedal = assignments.ToDictionary(assignment => assignment.Pedal);
        foreach (var pedal in byPedal.Keys)
        {
            if (pedal is < 1 or > 3)
            {
                throw new ArgumentException($"ペダル番号は1～3です: {pedal}");
            }
        }

        if (!byPedal.ContainsKey(1) || !byPedal.ContainsKey(2))
        {
            throw new ArgumentException(
                "安全のため、書込みにはペダル1とペダル2の両方の設定が必要です。");
        }

        Send(NoOperationReport(0));
        for (var pedal = 1; pedal <= 3; pedal++)
        {
            if (byPedal.TryGetValue(pedal, out var assignment) &&
                assignment.Kind != AssignmentKind.Undefined)
            {
                foreach (var report in EncodeAssignment(assignment))
                {
                    Send(report);
                }
            }
            else
            {
                Send(NoOperationReport(pedal));
            }
        }

        Send(NoOperationReport(4));
        Send(NoOperationReport(5));
        Send((byte[])EndReport.Clone());
    }

    internal static PedalAssignment DecodeAssignment(int pedal, byte[] response)
    {
        if (response.Length != ReportLength)
        {
            throw new ArgumentException($"Feature Report長が不正です: {response.Length}");
        }

        var raw = Convert.ToHexString(response);
        var typeOrModifier = response[1];
        if (typeOrModifier is >= 0x80 and <= 0x82 || typeOrModifier == 0x84)
        {
            return new PedalAssignment
            {
                Pedal = pedal,
                Kind = AssignmentKind.Mouse,
                MouseButton = MouseButtonCodec.FromProtocolCode(typeOrModifier),
                RawReport = raw,
            };
        }

        if (typeOrModifier == 0xFF)
        {
            return new PedalAssignment
            {
                Pedal = pedal,
                Kind = AssignmentKind.Undefined,
                RawReport = raw,
            };
        }

        var keys = new List<byte>();
        for (var index = 3; index <= 7 && response[index] != 0; index++)
        {
            keys.Add(response[index]);
        }

        return new PedalAssignment
        {
            Pedal = pedal,
            Kind = keys.Count == 0 ? AssignmentKind.Undefined : AssignmentKind.Keyboard,
            ModifierMask = typeOrModifier,
            KeyCodes = keys,
            RawReport = raw,
        };
    }

    internal static IReadOnlyList<byte[]> EncodeAssignment(PedalAssignment assignment)
    {
        var data = new byte[16];
        switch (assignment.Kind)
        {
            case AssignmentKind.Keyboard:
                if (assignment.KeyCodes.Count is < 1 or > 5)
                {
                    throw new ArgumentException("キーボード設定には1～5個のキーが必要です。");
                }

                KeyTemplate.CopyTo(data, 0);
                data[1] = checked((byte)assignment.Pedal);
                data[4] = assignment.ModifierMask;
                for (var index = 0; index < assignment.KeyCodes.Count; index++)
                {
                    data[KeyPositions[index]] = assignment.KeyCodes[index];
                }

                break;

            case AssignmentKind.Mouse:
                MouseTemplate.CopyTo(data, 0);
                data[1] = checked((byte)assignment.Pedal);
                data[4] = MouseButtonCodec.ToProtocolCode(
                    assignment.MouseButton ??
                    throw new ArgumentException("マウスボタンが指定されていません。"));
                break;

            default:
                throw new ArgumentException("未設定状態は書き込めません。");
        }

        return [data[..ReportLength], data[ReportLength..]];
    }

    private void Send(byte[] report)
    {
        _transport.SetFeature(report);
        if (_writeDelay > TimeSpan.Zero)
        {
            Thread.Sleep(_writeDelay);
        }
    }

    private static byte[] NoOperationReport(int slot) =>
        [ReportId, checked((byte)slot), 0x00, 0xFF, 0x00, 0x00, 0x00, 0x00];
}
