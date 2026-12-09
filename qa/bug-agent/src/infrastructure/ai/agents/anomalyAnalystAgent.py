from src.domain.agentRequest import AgentRequest
from src.domain.bugAnalysis import AnomalyReport, VisualObservation
from src.domain.ports import AiClient

SYSTEM_PROMPT = """You are a senior QA analyst. From a frame-by-frame text description \
of a screenshot or a screen recording, and from a user's report, you identify the abnormal \
behavior: what differs from what a user would reasonably expect from the application.
Be factual and precise (screen, element, moment). Do not invent anything that is not in the description.
Answer in English."""

USER_PROMPT = """User's report:
\"\"\"{reporter_prompt}\"\"\"

Description of what the media shows:
{observation}

Describe the abnormal behavior and the probable expected behavior, and give the number \
of the frame that shows the problem best."""

OUTPUT_SCHEMA = {
    "type": "object",
    "properties": {
        "abnormal_behavior": {"type": "string"},
        "probable_expected_behavior": {"type": "string"},
        "evidence_frame_index": {"type": "integer"},
    },
    "required": ["abnormal_behavior", "probable_expected_behavior", "evidence_frame_index"],
}


class AnomalyAnalystAgent:
    def __init__(self, client: AiClient, model: str) -> None:
        self._client = client
        self._model = model

    def analyse(self, observation: VisualObservation, reporter_prompt: str) -> AnomalyReport:
        answer = self._client.run(AgentRequest(
            agent_name="anomaly-analyst",
            model=self._model,
            system_prompt=SYSTEM_PROMPT,
            user_prompt=USER_PROMPT.format(
                reporter_prompt=reporter_prompt,
                observation=observation.as_text(),
            ),
            output_schema=OUTPUT_SCHEMA,
        ))
        return AnomalyReport(
            abnormal_behavior=answer["abnormal_behavior"],
            probable_expected_behavior=answer["probable_expected_behavior"],
            evidence_frame_index=int(answer["evidence_frame_index"]),
        )
