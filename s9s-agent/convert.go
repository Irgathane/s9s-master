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

func toPBContainer(c types.Container) *pb.Container {
	labels := make(map[string]string, len(c.Labels))
	for k, v := range c.Labels {
		labels[k] = v
	}
	ports := make(map[string]string, len(c.Ports))
	for k, v := range c.Ports {
		ports[k] = v
	}
	return &pb.Container{
		Id:         c.ID,
		Name:       c.Name,
		Image:      c.Image,
		ImageId:    c.ImageID,
		State:      pb.ContainerState(c.State),
		Status:     c.Status,
		Labels:     labels,
		Ports:      ports,
		CreatedAt:  c.CreatedAt.Unix(),
		StartedAt:  c.StartedAt.Unix(),
		FinishedAt: c.FinishedAt.Unix(),
		Host:       toPBHostRef(c.Host),
	}
}

func toPBContainerLogsResponse(resp *types.ContainerLogsResponse) *pb.ContainerLogsResponse {
	out := &pb.ContainerLogsResponse{
		IsTail:      resp.IsTail,
		StreamEnded: resp.StreamEnded,
		EndReason:   resp.EndReason,
	}
	if resp.Entry != nil {
		out.Entry = &pb.ContainerLogEntry{
			TimestampUs: resp.Entry.Timestamp.UnixMicro(),
			Message:     resp.Entry.Message,
			IsStdout:    resp.Entry.IsStdout,
			IsStderr:    resp.Entry.IsStderr,
		}
	}
	return out
}

func toPBContainerStatsResponse(resp *types.ContainerStatsResponse) *pb.ContainerStatsResponse {
	out := &pb.ContainerStatsResponse{StreamEnded: resp.StreamEnded}
	if resp.Stats != nil {
		out.Stats = &pb.ContainerStats{
			ContainerId:     resp.Stats.ContainerID,
			TimestampUs:     resp.Stats.Timestamp.UnixMicro(),
			CpuTotalUsage:   resp.Stats.CPUTotalUsage,
			CpuSystemUsage:  resp.Stats.CPUSystemUsage,
			CpuOnlineCpus:   resp.Stats.CPUOnlineCPUs,
			MemoryUsage:     resp.Stats.MemoryUsage,
			MemoryLimit:     resp.Stats.MemoryLimit,
			MemoryMaxUsage:  resp.Stats.MemoryMaxUsage,
			NetworkRxBytes:  resp.Stats.NetworkRxBytes,
			NetworkTxBytes:  resp.Stats.NetworkTxBytes,
			BlockReadBytes:  resp.Stats.BlockReadBytes,
			BlockWriteBytes: resp.Stats.BlockWriteBytes,
			PidsCurrent:     resp.Stats.PIDsCurrent,
		}
	}
	return out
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
