from enum import Enum


class PolicyChangeActivatedStatus(str, Enum):
    ACTIVATED = "activated"

    def __str__(self) -> str:
        return str(self.value)
