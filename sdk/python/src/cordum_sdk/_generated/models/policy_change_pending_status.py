from enum import Enum


class PolicyChangePendingStatus(str, Enum):
    PENDING_APPROVAL = "pending_approval"

    def __str__(self) -> str:
        return str(self.value)
