from pathlib import Path
from invoke import Exit, task


REPOSITORY_ROOT = Path(__file__).resolve().parent
PROJECT_ROOT = REPOSITORY_ROOT / "qubit-ia"
BINARY_PATH = PROJECT_ROOT / "qubit-ia"


@task
def test(c):
    """Run the Go test suite for qubit-ia."""
    with c.cd(str(PROJECT_ROOT)):
        c.run("go test ./...")


@task
def build(c):
    """Build the qubit-ia binary inside the qubit-ia/ directory."""
    with c.cd(str(PROJECT_ROOT)):
        c.run("go build -o qubit-ia ./cmd/qubit-ia")


@task(help={"args": "Arguments to pass to the binary (e.g. 'chat')."})
def run(c, args=""):
    """Run the qubit-ia binary if it exists."""
    if not BINARY_PATH.is_file():
        raise Exit(
            f"Error: binary '{BINARY_PATH}' does not exist. "
            "Run 'invoke build' first.",
            code=1,
        )

    cmd = f"./{BINARY_PATH.name} {args}".strip()
    with c.cd(str(PROJECT_ROOT)):
        c.run(cmd, pty=True)