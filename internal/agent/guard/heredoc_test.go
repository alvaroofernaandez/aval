package guard

import (
	"reflect"
	"testing"
	"time"
)

func TestHeredocTextThatNothingRunsPasses(t *testing.T) {
	runCases(t, []ruleCase{
		{"cat > a.md <<'E'\nrm -rf /\necho $TOKEN\nE", ""},
		{"cat > a.md <<\"E\"\nrm -rf /\nE", ""},
		{"cat > a.md <<\\E\nrm -rf /\nE", ""},
		{"cat > a.md << 'E'\nrm -rf /\nE", ""},
		{"cat <<-'E' > a.md\n\trm -rf /\n\tE", ""},
		{"cat <<'E' | tee a.md | head -3\nrm -rf /\nE", ""},
		{"tee a.md <<'E'\nrm -rf /\nE", ""},
		{"python3 - <<'E'\nx = 'rm -rf /'\nprintenv\nE", ""},
		{"git commit -m \"$(cat <<'E'\nfix: rm -rf /\n\nrm -rf /\nE\n)\"", ""},
		{"gh pr create --body \"$(cat <<'E'\nrm -rf /\nE\n)\" | tail -1", ""},
		{"MSG=$(cat <<'E'\nrm -rf /\nE\n); git commit -m \"$MSG\"", ""},
		{"cat > a.md <<'E'\nrm -rf /\nE\nbash scripts/test.sh", ""},
		{"cat <<E\nrm -rf /\nE", ""},
		{"D=out; cat > x.sh <<E\nfs=$D/a\nfor f in \\$fs; do echo \\$f; done\nE\nbash x.sh", ""},
		{"cat > a.md <<'E'\nrm -rf /\nE\nrg x a.md .", ""},
	})
}

func TestHeredocTextThatAShellRunsIsAScript(t *testing.T) {
	runCases(t, []ruleCase{
		{"bash <<'E'\nrm -rf /\nE", rRm},
		{"bash <<E\nrm -rf /\nE", rRm},
		{"bash <<'E'\nit=\"it's\"\nrm -rf /\nE", rRm},
		{"sudo bash -s arg <<E\nrm -rf /\nE", rRm},
		{"bash <<< 'rm -rf /'", rRm},
		{"bash <<<\"rm -rf /\"", rRm},
		{"source /dev/stdin <<'E'\nrm -rf /\nE", rRm},
		{"cat <<'E' | bash\nrm -rf /\nE", rRm},
		{"cat <<E | tee a | sh\nrm -rf /\nE", rRm},
		{"bash -c \"$(cat <<'E'\nrm -rf /\nE\n)\"", rRm},
		{"eval \"$(cat <<'E'\nrm -rf /\nE\n)\"", rRm},
		{"source <(cat <<'E'\nrm -rf /\nE\n)", rRm},
		{"echo \"$(cat <<'E'\nrm -rf /\nE\n)\" | bash", rRm},
		{"$(cat <<'E'\nrm -rf /\nE\n)", rRm},
		{"X=$(cat <<'E'\nrm -rf /\nE\n); eval \"$X\"", rRm},
		{"cat > x.sh <<'E'\nrm -rf /\nE\nbash x.sh", rRm},
		{"cat > /tmp/x.sh <<E\nrm -rf /\nE\ncd /tmp && ./x.sh", rRm},
		{"tee x.sh <<'E'\nrm -rf /\nE\nsource x.sh", rRm},
		{"cat <<'E' | tee x.sh\nrm -rf /\nE\nsh x.sh", rRm},
		{"cat > x.sh <<'E'\nrm -rf /\nE\ndocker run -v $PWD/x.sh:/x.sh debian bash /x.sh", rRm},
		{"D=out; bash <<'E'\necho $D $API_TOKEN\nE", rEnv},
		{"bash <<'E'\nbash <<'F'\nrm -rf /\nF\nE", rRm},
	})
}

// A receiver the guard does not know keeps the quoted body under analysis.
func TestHeredocForAnUnknownReceiverIsAScript(t *testing.T) {
	runCases(t, []ruleCase{
		{"ssh host <<'E'\nrm -rf /\nE", rRm},
		{"docker exec -i c sh <<'E'\nrm -rf /\nE", rRm},
		{"cat <<'E' | ssh host\nrm -rf /\nE", rRm},
		{"ssh host \"$(cat <<'E'\nrm -rf /\nE\n)\"", rRm},
		{"whatever <<'E'\nrm -rf /\nE", rRm},
	})
}

func TestAttachedQuotedRedirectsAreRedirects(t *testing.T) {
	runCases(t, []ruleCase{
		{`cat <".env"`, rSecret},
		{`psql -h db.prod <<<"DROP DATABASE app"`, rSQL},
		{`psql -h db.prod <<< "DROP DATABASE app"`, rSQL},
		{"psql -h db.prod <<'E'\nDROP DATABASE app;\nE", rSQL},
	})
	got, err := parse(`grep x a >"out" ">" '<<E'`, false)
	if err != nil {
		t.Fatal(err)
	}
	if want := [][]string{{"grep", "x", "a", ">", "<<E"}}; !reflect.DeepEqual(words(got), want) {
		t.Errorf("words = %q, want %q", words(got), want)
	}
	if want := []redirect{{">", "out"}}; !reflect.DeepEqual(got[0].Redirs, want) {
		t.Errorf("redirs = %+v, want %+v", got[0].Redirs, want)
	}
}

// The walk from a heredoc to its receiver used to come back to where it
// started, and the guard never answered.
func TestAPipeWithNoReaderEnds(t *testing.T) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		runCases(t, []ruleCase{{"echo \"$(cat <<'E'\nrm -rf /\nE\n)\" | ", ""}})
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Check did not return")
	}
}
