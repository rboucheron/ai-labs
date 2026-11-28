# AI-Labs
personal agent framework for automated software testing, test case generation, and continuous project QA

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
