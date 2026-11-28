from pathlib import Path

from invoke import task


REPOSITORY_ROOT = Path(__file__).resolve().parent
PROJECT_ROOT = REPOSITORY_ROOT / "qubit-ia"


@task
def test(c):
    with c.cd(str(PROJECT_ROOT)):
        c.run("go test ./...")


@task
def build(c):
    with c.cd(str(PROJECT_ROOT)):
        c.run("go build -o qubit-ia ./cmd/qubit-ia")
