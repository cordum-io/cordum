from typing import Any, Dict, Type, TypeVar

from typing import List


from attrs import define as _attrs_define
from attrs import field as _attrs_field


from ..models.policy_change_pending_status import PolicyChangePendingStatus


T = TypeVar("T", bound="PolicyChangePending")


@_attrs_define
class PolicyChangePending:
    """
    Attributes:
        status (PolicyChangePendingStatus):
        change_id (str): Id to pass to approvePolicyChange.
    """

    status: PolicyChangePendingStatus
    change_id: str
    additional_properties: Dict[str, Any] = _attrs_field(init=False, factory=dict)

    def to_dict(self) -> Dict[str, Any]:
        status = self.status.value

        change_id = self.change_id

        field_dict: Dict[str, Any] = {}
        field_dict.update(self.additional_properties)
        field_dict.update(
            {
                "status": status,
                "change_id": change_id,
            }
        )

        return field_dict

    @classmethod
    def from_dict(cls: Type[T], src_dict: Dict[str, Any]) -> T:
        d = src_dict.copy()
        status = PolicyChangePendingStatus(d.pop("status"))

        change_id = d.pop("change_id")

        policy_change_pending = cls(
            status=status,
            change_id=change_id,
        )

        policy_change_pending.additional_properties = d
        return policy_change_pending

    @property
    def additional_keys(self) -> List[str]:
        return list(self.additional_properties.keys())

    def __getitem__(self, key: str) -> Any:
        return self.additional_properties[key]

    def __setitem__(self, key: str, value: Any) -> None:
        self.additional_properties[key] = value

    def __delitem__(self, key: str) -> None:
        del self.additional_properties[key]

    def __contains__(self, key: str) -> bool:
        return key in self.additional_properties
