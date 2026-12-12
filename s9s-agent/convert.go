package main

import (
	pb "github.com/eneso/s9s-core/gen/proto"
	"github.com/eneso/s9s-core/pkg/types"
)

func localHostRef() types.HostRef {
	return types.HostRef{Name: "local", Address: "127.0.0.1"}
}

func toPBHostRef(h types.HostRef) *pb.HostRef {
	return &pb.HostRef{Name: h.Name, Address: h.Address, AgentPort: h.AgentPort}
}

func toPBUnit(u types.Unit) *pb.Unit {
	props := make(map[string]string, len(u.Properties))
	for k, v := range u.Properties {
		props[k] = v
	}
	return &pb.Unit{
		Name:         u.Name,
		Description:  u.Description,
		LoadState:    pb.UnitLoadState(u.LoadState),
		ActiveState:  pb.UnitActiveState(u.ActiveState),
		SubState:     pb.UnitSubState(u.SubState),
		MainPid:      u.MainPID,
		FragmentPath: u.FragmentPath,
		Properties:   props,
		Host:         toPBHostRef(u.Host),
	}
}

func toPBStreamLogsResponse(resp *types.StreamLogsResponse) *pb.StreamLogsResponse {
	out := &pb.StreamLogsResponse{
		IsTail:      resp.IsTail,
		StreamEnded: resp.StreamEnded,
		EndReason:   resp.EndReason,
	}
	if resp.Entry != nil {
		fields := make(map[string]string, len(resp.Entry.Fields))
		for k, v := range resp.Entry.Fields {
			fields[k] = v
		}
		out.Entry = &pb.LogEntry{
			TimestampUs:      resp.Entry.Timestamp.UnixMicro(),
			Message:          resp.Entry.Message,
			Priority:         resp.Entry.Priority,
			UnitName:         resp.Entry.UnitName,
			SyslogIdentifier: resp.Entry.SyslogIdentifier,
			Fields:           fields,
		}
	}
	return out
}
