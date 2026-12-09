import re

from src.domain.bugTicket import IssueLabel

_BUG_WORD = re.compile(r"\bbug\b", re.IGNORECASE)


class BugLabelPolicy:
    def __init__(self, preferred_label: str | None = None) -> None:
        self._preferred_label = (preferred_label or "").strip().lower()

    def find_bug_labels(self, labels: list[IssueLabel]) -> list[IssueLabel]:
        return [label for label in labels if _BUG_WORD.search(label.name)]

    def pick(self, labels: list[IssueLabel]) -> IssueLabel | None:
        candidates = self.find_bug_labels(labels)
        if not candidates:
            return None
        for label in candidates:
            if self._preferred_label and label.name.lower() == self._preferred_label:
                return label
        for label in candidates:
            if label.name.lower() == "bug":
                return label
        return min(candidates, key=lambda label: (len(label.name), label.name))
