package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
	pb "github.com/eneso/s9s-core/gen/proto"
	"github.com/eneso/s9s-core/pkg/auth"
	s9sgrpc "github.com/eneso/s9s-core/pkg/grpc"
	"github.com/eneso/s9s-core/pkg/types"
	"google.golang.org/grpc"
	"google.golang.org/grpc/test/bufconn"
)

type stubSystemdService struct {
	pb.UnimplementedSystemdServiceServer
}

func (s *stubSystemdService) ListUnits(ctx context.Context, req *pb.ListUnitsRequest) (*pb.ListUnitsResponse, error) {
	return &pb.ListUnitsResponse{Units: []*pb.Unit{
		{Name: "cron.service", Description: "Regular background program processing daemon",
			ActiveState: pb.UnitActiveState_ACTIVE_STATE_ACTIVE, SubState: pb.UnitSubState_SUB_STATE_RUNNING},
		{Name: "nginx.service", Description: "A high performance web server",
			ActiveState: pb.UnitActiveState_ACTIVE_STATE_ACTIVE, SubState: pb.UnitSubState_SUB_STATE_RUNNING},
		{Name: "dummy1.service", Description: "Dummy Java Service 1",
			ActiveState: pb.UnitActiveState_ACTIVE_STATE_FAILED, SubState: pb.UnitSubState_SUB_STATE_FAILED},
	}}, nil
}

func unitsServiceWithStub(t *testing.T) *UnitsService {
	t.Helper()
	lis := bufconn.Listen(1024 * 1024)
	gs := grpc.NewServer()
	pb.RegisterSystemdServiceServer(gs, &stubSystemdService{})
	go gs.Serve(lis)
	t.Cleanup(gs.Stop)

	kp, err := auth.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	c, err := s9sgrpc.NewClientWithToken("passthrough:///bufnet", auth.NewToken(kp, "controller"), bufDialer(lis)...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return NewUnitsService(c)
}

func waitUnitsRefresh(t *testing.T, v *unitsView) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for v.checking && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if v.checking {
		t.Fatal("units refresh never finished")
	}
}

func TestUnitsFilterNarrowsAndClears(t *testing.T) {
	test.NewApp()
	w := test.NewWindow(nil)
	defer w.Close()
	v := newUnitsView(w, "vm-web", unitsServiceWithStub(t), types.HostRef{}, nil)
	w.SetContent(v.content())
	waitUnitsRefresh(t, v)

	if len(v.filtered) != 3 {
		t.Fatalf("unfiltered = %d, want 3", len(v.filtered))
	}
	if !strings.Contains(v.countsLabel.Text, "1 failed") {
		t.Errorf("counts = %q, want 1 failed", v.countsLabel.Text)
	}

	// Typing into the filter narrows by name or description, case-insensitive.
	test.Type(v.filterEntry, "JAVA")
	if len(v.filtered) != 1 || v.filtered[0].Name != "dummy1.service" {
		t.Fatalf("filter JAVA = %+v", v.filtered)
	}

	test.Type(v.filterEntry, "x")
	if len(v.filtered) != 0 {
		t.Fatalf("filter JAVAx = %+v, want none", v.filtered)
	}

	v.filterEntry.SetText("")
	if len(v.filtered) != 3 {
		t.Fatalf("cleared filter = %d, want 3", len(v.filtered))
	}
}

func TestUnitsRowSelectInvokesCallback(t *testing.T) {
	test.NewApp()
	w := test.NewWindow(nil)
	defer w.Close()
	var got types.Unit
	v := newUnitsView(w, "vm-web", unitsServiceWithStub(t), types.HostRef{}, func(u types.Unit) { got = u })
	w.SetContent(v.content())
	waitUnitsRefresh(t, v)

	// Native sticky header: data rows start at index 0 (no hand-rolled row-0 header).
	v.table.Select(widget.TableCellID{Row: 0, Col: 0})
	if got.Name != "cron.service" {
		t.Errorf("onUnitSelect got %q, want cron.service", got.Name)
	}
}
