from enum import Enum


class AuditVerifyResultIntegrity(str, Enum):
    AUTHENTICATED = "authenticated"
    HASH_CHAIN_ONLY = "hash_chain_only"

    def __str__(self) -> str:
        return str(self.value)
