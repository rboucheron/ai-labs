class BugAgentError(Exception):
    pass


class UnsupportedMediaError(BugAgentError):
    pass


class FrameExtractionError(BugAgentError):
    pass


class AgentCallError(BugAgentError):
    pass


class IssueTrackerError(BugAgentError):
    pass


class ConfigurationError(BugAgentError):
    pass
