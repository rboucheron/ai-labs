package cli

import (
	"reflect"
	"testing"
)

func TestReorderTicketRunArgsSupportsFlagsAfterTicketID(t *testing.T) {
	input:=[]string{"ticket-123","--model","qwen3.5:4b","--timeout","45m","--on-success=done"}
	got:=reorderTicketRunArgs(input)
	want:=[]string{"--model","qwen3.5:4b","--timeout","45m","--on-success=done","ticket-123"}
	if !reflect.DeepEqual(got,want) { t.Fatalf("reorderTicketRunArgs()=%v, want %v",got,want) }
}
