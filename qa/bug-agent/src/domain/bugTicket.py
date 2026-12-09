from dataclasses import dataclass


@dataclass(frozen=True)
class IssueLabel:
    name: str
    description: str = ""


@dataclass(frozen=True)
class BugTicket:
    title: str
    observed_behavior: str
    expected_behavior: str
    affected_product: str
    steps_to_reproduce: list[str]
    reporter_description: str

    def to_markdown(self, evidence_markdown: list[str]) -> str:
        steps = "\n".join(f"{i}. {step}" for i, step in enumerate(self.steps_to_reproduce, 1))
        sections = [
            "## Observed behavior",
            self.observed_behavior,
            "## Expected behavior",
            self.expected_behavior,
            "## Affected product",
            self.affected_product,
        ]
        if steps:
            sections += ["## Steps to reproduce", steps]
        sections += ["## Reporter's description", f"> {self.reporter_description}"]
        if evidence_markdown:
            sections += ["## Evidence", "\n\n".join(evidence_markdown)]
        return "\n\n".join(sections)


@dataclass(frozen=True)
class CreatedIssue:
    iid: int
    url: str
    label: str
