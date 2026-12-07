package backup

import "testing"

func TestProductionManagerReadsTheJoinsOfItsStateDirectory(t *testing.T) {
	if NewManager(t.TempDir(), t.TempDir(), "").Exec.Joins == nil {
		t.Fatal("the backup's executor has no joins, so its rendered configuration would miss the join file")
	}
}
