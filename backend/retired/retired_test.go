package retired

import (
	"fmt"
	"testing"
)

func TestKeysAreKeptForAWhileAndNotForever(t *testing.T) {
	dir := t.TempDir()
	run, data := dir+"/run", dir+"/data"
	Add(run, data, "old", Entry{Device: "d_1", Person: "Anna", Name: "Phone", At: 1000})
	Add(run, data, "", Entry{At: 1000})
	Add(run, data, "gone", Entry{Person: "Boris", Name: "Laptop", At: 2000})
	all := Read(File(data))
	if len(all) != 2 || all["old"].Device != "d_1" || all["gone"].Device != "" || all["gone"].Name != "Laptop" {
		t.Fatalf("two keys: %+v", all)
	}
	// two months on, the first is let go of when the next one comes
	Add(run, data, "new", Entry{Device: "d_2", At: 1000 + Keep + 1})
	all = Read(File(data))
	if _, kept := all["old"]; kept || len(all) != 2 {
		t.Errorf("a key older than the keep: %+v", all)
	}
	// and never more than the most, the newest
	for i := 0; i < Most+20; i++ {
		Add(run, data, fmt.Sprintf("k%03d", i), Entry{At: int64(1000 + Keep + 10 + i)})
	}
	all = Read(File(data))
	if _, kept := all["k000"]; kept || len(all) != Most {
		t.Errorf("%d keys kept, the oldest among them: %v", len(all), kept)
	}
	if _, kept := all[fmt.Sprintf("k%03d", Most+19)]; !kept {
		t.Error("the newest key was let go of")
	}
}
