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
