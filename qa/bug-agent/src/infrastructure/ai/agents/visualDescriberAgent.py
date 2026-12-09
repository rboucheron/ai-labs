from src.domain.agentRequest import AgentRequest
from src.domain.bugAnalysis import FrameDescription, VisualObservation
from src.domain.mediaFile import Frame
from src.domain.ports import AiClient

SYSTEM_PROMPT = """You are a QA observer. You receive screenshots of an application \
(a single image, or the frames of a screen recording in chronological order).
Describe precisely and objectively what is visible on each frame: the screen shown, \
readable text, interface elements, the user's action, and what changed since the previous frame.
Do not interpret and do not judge whether it is a bug: describe only the visible facts.
Answer in English."""

USER_PROMPT = """Context given by the person reporting the problem:
\"\"\"{reporter_prompt}\"\"\"

Analyse the image or images above, describe precisely what happens on each frame, \
then summarise the sequence in two or three sentences."""

OUTPUT_SCHEMA = {
    "type": "object",
    "properties": {
        "summary": {"type": "string"},
        "frames": {
            "type": "array",
            "items": {
                "type": "object",
                "properties": {
                    "frame_index": {"type": "integer"},
                    "description": {"type": "string"},
                },
                "required": ["frame_index", "description"],
            },
        },
    },
    "required": ["summary", "frames"],
}


class VisualDescriberAgent:
    def __init__(self, client: AiClient, model: str) -> None:
        self._client = client
        self._model = model

    def describe(self, frames: list[Frame], reporter_prompt: str) -> VisualObservation:
        answer = self._client.run(AgentRequest(
            agent_name="visual-describer",
            model=self._model,
            system_prompt=SYSTEM_PROMPT,
            user_prompt=USER_PROMPT.format(reporter_prompt=reporter_prompt),
            output_schema=OUTPUT_SCHEMA,
            images=tuple(frames),
        ))
        timestamps = {frame.index: frame.timestamp_seconds for frame in frames}
        return VisualObservation(
            summary=answer["summary"],
            frames=[
                FrameDescription(
                    frame_index=item["frame_index"],
                    timestamp_seconds=timestamps.get(item["frame_index"], 0.0),
                    description=item["description"],
                )
                for item in answer["frames"]
            ],
        )
