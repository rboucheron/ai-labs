from src.domain.agentRequest import AgentRequest
from src.domain.bugTicket import IssueLabel
from src.domain.errors import AgentCallError
from src.domain.ports import AiClient

SYSTEM_PROMPT = """You classify GitLab tickets. From a list of labels, you pick the one \
closest to a bug report (defect, anomaly, regression, incident, fix...).
You must answer with a label name from the list, spelled exactly as it appears."""

USER_PROMPT = """Available labels (name — description):
{labels}

Which label best matches a bug?"""

OUTPUT_SCHEMA = {
    "type": "object",
    "properties": {"label_name": {"type": "string"}},
    "required": ["label_name"],
}


class LabelSelectorAgent:
    def __init__(self, client: AiClient, model: str) -> None:
        self._client = client
        self._model = model

    def select(self, labels: list[IssueLabel]) -> IssueLabel:
        listing = "\n".join(f"- {label.name} — {label.description}".rstrip(" —") for label in labels)
        answer = self._client.run(AgentRequest(
            agent_name="label-selector",
            model=self._model,
            system_prompt=SYSTEM_PROMPT,
            user_prompt=USER_PROMPT.format(labels=listing),
            output_schema=OUTPUT_SCHEMA,
        ))
        chosen = answer["label_name"].strip().lower()
        for label in labels:
            if label.name.lower() == chosen:
                return label
        raise AgentCallError(f"[label-selector] picked an unknown label: {answer['label_name']}")
