import re
import shlex
from pathlib import Path
from invoke import Exit, task


REPOSITORY_ROOT = Path(__file__).resolve().parent
PROJECT_ROOT = REPOSITORY_ROOT / "ia-cli"
OLLAMA_CLIENT_ROOT = REPOSITORY_ROOT / "client" / "ollama"
BINARY_PATH = PROJECT_ROOT / "ia-cli"
GITHUB_REPO = "rboucheron/ai-labs"
TAG_PREFIX = "ia-cli-v"  # Isolates ia-cli releases inside the ai-labs monorepo


def _build_binary(c, version: str | None = None):
    """Build the binary with the supplied version."""
    version = version or "dev"
    if not re.fullmatch(r"(?:dev|\d+\.\d+\.\d+)", version):
        raise Exit(
            "Error: version must be 'dev' or a semantic version such as '1.2.3'.",
            code=1,
        )

    ldflags = shlex.quote(
        f"-X=github.com/rboucheron/ai-labs/ia-cli/internal/cli.version={version}"
    )
    with c.cd(str(PROJECT_ROOT)):
        c.run(f"go build -ldflags={ldflags} -o ia-cli ./cmd/ia-cli")


def _get_latest_version(c) -> tuple[int, int, int] | None:
    """Retrieve the latest version from existing Git tags."""
    c.run("git fetch --tags", hide=True, warn=True)
    res = c.run(f"git tag -l '{TAG_PREFIX}*'", hide=True)
    tags = res.stdout.strip().splitlines()

    versions = []
    pattern = re.compile(rf"^{re.escape(TAG_PREFIX)}(\d+)\.(\d+)\.(\d+)$")
    for tag in tags:
        match = pattern.match(tag.strip())
        if match:
            versions.append(tuple(map(int, match.groups())))

    return max(versions) if versions else None


def _run_tests(c):
    with c.cd(str(OLLAMA_CLIENT_ROOT)):
        c.run("go test ./...")
    with c.cd(str(PROJECT_ROOT)):
        c.run("go test ./...")


@task
def test(c):
    """Run the Go test suite for ia-cli."""
    _run_tests(c)


@task(help={"version": "Version to embed in the binary (defaults to 'dev')."})
def build(c, version="dev"):
    """Build the binary with the requested version."""
    _build_binary(c, version)


@task(help={"args": "Arguments to pass to the binary (e.g. 'chat')."})
def run(c, args=""):
    """Run the ia-cli binary if it exists."""
    if not BINARY_PATH.is_file():
        raise Exit(
            f"Error: binary '{BINARY_PATH}' does not exist. "
            "Run 'invoke build' first.",
            code=1,
        )

    cmd = f"./{BINARY_PATH.name} {args}".strip()
    with c.cd(str(PROJECT_ROOT)):
        c.run(cmd, pty=True)

@task
def run_web_server(c):
    """Run the web server."""
    import subprocess
    subprocess.run(['npm', 'run', 'dev'], cwd='web')

@task(
    help={
        "version": "Release version to publish (e.g., 1.2.3).",
        "notes": "Custom release notes (auto-generated from commits if omitted).",
        "dry_run": "Run tests and build the requested version without publishing to GitHub.",
    },
)
def release(c, version, notes="", dry_run=False):
    """Test, build, and publish a new GitHub release for ia-cli."""
    if not re.fullmatch(r"\d+\.\d+\.\d+", version):
        raise Exit("Error: release version must use the format '1.2.3'.", code=1)

    status = c.run("git status --porcelain", hide=True).stdout.strip()
    if status and not dry_run:
        raise Exit(
            "Error: working directory contains uncommitted changes. "
            "Commit or stash your changes before creating a release.",
            code=1,
        )

    current_version = _get_latest_version(c)
    tag_name = f"{TAG_PREFIX}{version}"

    if c.run(f"git tag -l '{tag_name}'", hide=True).stdout.strip():
        raise Exit(f"Error: release tag '{tag_name}' already exists.", code=1)

    current_str = ".".join(map(str, current_version)) if current_version else "none"
    print(f"📦 Current version: {current_str}")
    print(f"🚀 Release version: {version} (Tag: {tag_name})")

    _run_tests(c)
    _build_binary(c, version)

    if dry_run:
        print("🔍 Dry-run mode enabled: stopping before creating the tag and pushing to GitHub.")
        return

    with c.cd(str(REPOSITORY_ROOT)):
        c.run(f'git tag -a "{tag_name}" -m "Release ia-cli {version}"')
        c.run(f'git push origin "{tag_name}"')

        notes_flag = f'--notes "{notes}"' if notes else "--generate-notes"
        c.run(
            f'gh release create "{tag_name}" "{BINARY_PATH}" '
            f'--repo "{GITHUB_REPO}" '
            f'--title "ia-cli v{version}" '
            f'{notes_flag}'
        )

    print(f"✅ Release {tag_name} successfully published to https://github.com/{GITHUB_REPO}/releases")