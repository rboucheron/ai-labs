import mimetypes
from pathlib import Path
from urllib.parse import quote

import requests

from src.domain.bugTicket import CreatedIssue, IssueLabel
from src.domain.errors import IssueTrackerError
from src.infrastructure.config.appConfig import GitlabConfig

_TIMEOUT_SECONDS = 60
_PAGE_SIZE = 100


class GitlabClient:
    def __init__(self, config: GitlabConfig) -> None:
        project = quote(config.project_id, safe="")
        self._project_url = f"{config.url}/api/v4/projects/{project}"
        self._session = requests.Session()
        self._session.headers["PRIVATE-TOKEN"] = config.token

    def list_labels(self) -> list[IssueLabel]:
        labels: list[IssueLabel] = []
        page = 1
        while page:
            response = self._request(
                "GET", "/labels",
                params={"per_page": _PAGE_SIZE, "page": page, "include_ancestor_groups": "true"},
            )
            labels += [
                IssueLabel(name=item["name"], description=item.get("description") or "")
                for item in response.json()
            ]
            next_page = response.headers.get("X-Next-Page", "")
            page = int(next_page) if next_page else 0
        return labels

    def upload_file(self, path: Path) -> str:
        mime_type = mimetypes.guess_type(path.name)[0] or "application/octet-stream"
        with path.open("rb") as file:
            response = self._request("POST", "/uploads", files={"file": (path.name, file, mime_type)})
        return response.json()["markdown"]

    def create_issue(self, title: str, description: str, labels: list[str]) -> CreatedIssue:
        response = self._request(
            "POST", "/issues",
            data={"title": title, "description": description, "labels": ",".join(labels)},
        )
        issue = response.json()
        return CreatedIssue(iid=issue["iid"], url=issue["web_url"], label=",".join(labels))

    def _request(self, method: str, path: str, **kwargs) -> requests.Response:
        try:
            response = self._session.request(
                method, self._project_url + path, timeout=_TIMEOUT_SECONDS, **kwargs
            )
        except requests.RequestException as error:
            raise IssueTrackerError(f"GitLab unreachable: {error}") from error
        if not response.ok:
            raise IssueTrackerError(
                f"GitLab {method} {path} → {response.status_code}: {response.text[:500]}"
            )
        return response
