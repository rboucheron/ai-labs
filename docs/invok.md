# invok 

## ia-cli

The Invoke tasks are defined at the repository root. Install Invoke and run them from here:

```sh
python3 -m venv .venv
source .venv/bin/activate
python -m pip install -r requirements-dev.txt
inv test
inv build
```

`inv test` runs the Go test suites for both `client/ollama` and `ia-cli`.

`inv build` creates the executable at `ia-cli/ia-cli`. Pass `--version` to embed a version; it defaults to `dev`:

```sh
inv build --version 1.2.3
./ia-cli/ia-cli version
```

For a release, pass the version explicitly. Invoke runs the tests, builds the binary with that version, and publishes it:

```sh
inv release --version 1.2.3
```

Add `--dry-run` to run tests and build without publishing.

`inv run` executes the compiled ia-cli/ia-cli binary if it exists. Pass CLI arguments using --args (or -a):

```sh 

inv run --args="chat"

```
