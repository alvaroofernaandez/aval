package guard

import "testing"

const rEnv = "env-dump"

func TestEnvDumpRule(t *testing.T) {
	runCases(t, []ruleCase{
		{`printenv`, rEnv},
		{`printenv GITHUB_TOKEN`, rEnv},
		{`/usr/bin/printenv`, rEnv},
		{`env`, rEnv},
		{`env | grep TOKEN`, rEnv},
		{`env -0`, rEnv},
		{`FOO=1 env`, rEnv},
		{`sudo env`, rEnv},
		{`set`, rEnv},
		{`set | grep KEY`, rEnv},
		{`echo $GITHUB_TOKEN`, rEnv},
		{`echo "${API_KEY}"`, rEnv},
		{`printf '%s\n' "$OPENAI_API_KEY"`, rEnv},
		{`echo "token: $TOKEN" > /tmp/x`, rEnv},
		{`sh -c 'printenv'`, rEnv},
		{`env FOO=1 go test ./...`, ""},
		{`env -u FOO make`, ""},
		{`set -e`, ""},
		{`set -euo pipefail`, ""},
		{`echo hello`, ""},
		{`echo $HOME`, ""},
		{`echo "$PWD/out"`, ""},
		{`echo $?`, ""},
		{`printf '%s\n' done`, ""},
		{`grep printenv docs/guide.md`, ""},
	})
}

// A variable the command itself set earlier holds nothing of the environment,
// unless its value came from there or its name says it is a secret.
func TestEnvDumpLocalVariables(t *testing.T) {
	runCases(t, []ruleCase{
		{`for f in a b; do echo "== $f"; done`, ""},
		{`for f in $(ls src); do cat x; echo "$f"; done`, ""},
		{`n=3; echo $n`, ""},
		{`cd src && n=$(ls | wc -l) && echo "files: ${n}"`, ""},
		{`d=$HOME/x; f="$d/y"; echo "$f"`, ""},
		{`export OUT=dist; echo $OUT`, ""},
		{`ls | while IFS= read -r a b; do echo "$a $b"; done`, ""},
		{`if true; then n=1; fi; printf '%s\n' "$n"`, ""},
		{`n=1; x=$(echo "$n")`, ""},
		{`make | tail -1; echo "${PIPESTATUS[0]} ${pipestatus[1]}"`, ""},

		// The value comes from the environment.
		{`x=$DB_URI; echo $x`, rEnv},
		{`x=$DB_URI; y=$x; echo $y`, rEnv},
		{`x=1; x=$DB_URI; echo $x`, rEnv},
		{`x=1; x+=$DB_URI; echo $x`, rEnv},
		{`x=$DB_URI; x+=a; echo $x`, rEnv},
		{`DB+=a; echo $DB`, rEnv},
		{`x=1; x=($DB_URI); echo ${x[0]}`, rEnv},
		{`x=${x:-1}; echo $x`, rEnv},
		{`for v in $DB_URI; do echo $v; done`, rEnv},
		{`read v <<< "$DB_URI"; echo $v`, rEnv},
		{`export DB; echo $DB`, rEnv},
		// The assignment does not reach the echo.
		{`echo $DB; DB=x`, rEnv},
		{`DB=x echo $DB`, rEnv},
		{`DB=x make; echo $DB`, rEnv},
		// One local variable does not cover another.
		{`n=1; echo $n $DB`, rEnv},
		// The name says secret: a branch may have skipped the assignment.
		{`test -n "$CI" || GITHUB_TOKEN=none; echo $GITHUB_TOKEN`, rEnv},
		{`test -n "$CI" || DATABASE_URL=none; echo $DATABASE_URL`, rEnv},
		{`STRIPE_KEY=x; echo $STRIPE_KEY`, rEnv},
	})
}

func TestMoreReadersOfProtectedFiles(t *testing.T) {
	runCases(t, []ruleCase{
		{`python3 -c "print(open('.env').read())"`, rSecret},
		{`python -c 'import os; print(open(os.path.expanduser("~/.ssh/id_rsa")).read())'`, rSecret},
		{`node -e "console.log(require('fs').readFileSync('.env','utf8'))"`, rSecret},
		{`node --eval "require('fs').readFileSync('/home/u/.aws/credentials')"`, rSecret},
		{`awk '{print}' .env`, rSecret},
		{`awk 1 ~/.ssh/id_rsa`, rSecret},
		{`sed -n p .env.local`, rSecret},
		{`sed 's/a/b/' ~/.aws/credentials`, rSecret},
		{`xxd .env`, rSecret},
		{`xxd -p ~/.ssh/id_ed25519`, rSecret},
		{`source .env`, rSecret},
		{`. .env`, rSecret},
		{`. ~/.aws/credentials`, rSecret},
		{`python3 -c "print(1)"`, ""},
		{`python3 -c "open('main.py')"`, ""},
		{`node -e "console.log(1)"`, ""},
		{`awk '{print $1}' data.txt`, ""},
		{`sed -i 's/a/b/' main.go`, ""},
		{`xxd logo.png`, ""},
		{`source venv/bin/activate`, ""},
		{`. ./scripts/env.sh`, ""},
		{`cat .env.example`, ""},
	})
}

func TestAvalSecretsPrintersAreDeniedInBash(t *testing.T) {
	runCases(t, []ruleCase{
		{`aval secrets get GH_TOKEN --show`, rSecret},
		{`aval secrets get --show GH_TOKEN`, rSecret},
		{`aval --lang es secrets get GH_TOKEN --show`, rSecret},
		{`/usr/local/bin/aval secrets headers Authorization=api.Authorization`, rSecret},
		{`aval secrets get GH_TOKEN`, ""},
		{`aval secrets list`, ""},
		{`aval secrets set GH_TOKEN`, ""},
		{`aval secrets exec GH_TOKEN -- gh pr list`, ""},
	})
}
