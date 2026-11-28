# invok 

## qubit-ia

The Invoke tasks are defined at the repository root. Install Invoke and run them from here:

```sh
python3 -m venv .venv
source .venv/bin/activate
python -m pip install -r requirements-dev.txt
inv test
inv build
```

`inv build` creates the executable at `qubit-ia/qubit-ia`.

`inv run` executes the compiled qubit-ia/qubit-ia binary if it exists. Pass CLI arguments using --args (or -a):

```sh 

inv run --args="chat"

```
