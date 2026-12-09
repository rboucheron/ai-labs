from src.domain.agentRequest import AgentRequest
from src.domain.bugAnalysis import AnomalyReport, VisualObservation
from src.domain.bugTicket import BugTicket
from src.domain.ports import AiClient

SYSTEM_PROMPT = """You write clear, short bug tickets for a product and tech team.
The ticket contains:
- title: a short, precise title (under 90 characters) that names the screen and the defect;
- observed_behavior: the observed behavior, factual;
- expected_behavior: the expected behavior;
- affected_product: the product or platform affected (e.g. desktop website, mobile web, iOS app, \
Android app, back office, hotel extranet), inferred from the screenshots; "Undetermined" if nothing shows it;
- steps_to_reproduce: the visible steps, in order (empty list if they cannot be inferred).
Do not invent any fact missing from the information provided.
Write the whole ticket in English, even if the inputs are in another language: translate them."""

USER_PROMPT = """Initial description from the reporter:
\"\"\"{reporter_prompt}\"\"\"

Description of the media by the observer agent:
{observation}

Analysis by the QA agent:
- Abnormal behavior: {abnormal}
- Probable expected behavior: {expected}

Write the ticket."""

OUTPUT_SCHEMA = {
    "type": "object",
    "properties": {
        "title": {"type": "string"},
        "observed_behavior": {"type": "string"},
        "expected_behavior": {"type": "string"},
        "affected_product": {"type": "string"},
        "steps_to_reproduce": {"type": "array", "items": {"type": "string"}},
    },
    "required": ["title", "observed_behavior", "expected_behavior", "affected_product", "steps_to_reproduce"],
}


class TicketWriterAgent:
    def __init__(self, client: AiClient, model: str) -> None:
        self._client = client
        self._model = model

    def write(
        self,
        reporter_prompt: str,
        observation: VisualObservation,
        anomaly: AnomalyReport,
    ) -> BugTicket:
        answer = self._client.run(AgentRequest(
            agent_name="ticket-writer",
            model=self._model,
            system_prompt=SYSTEM_PROMPT,
            user_prompt=USER_PROMPT.format(
                reporter_prompt=reporter_prompt,
                observation=observation.as_text(),
                abnormal=anomaly.abnormal_behavior,
                expected=anomaly.probable_expected_behavior,
            ),
            output_schema=OUTPUT_SCHEMA,
        ))
        return BugTicket(
            title=answer["title"].strip(),
            observed_behavior=answer["observed_behavior"],
            expected_behavior=answer["expected_behavior"],
            affected_product=answer["affected_product"],
            steps_to_reproduce=list(answer.get("steps_to_reproduce") or []),
            reporter_description=reporter_prompt,
        )
