from typing import Any, Dict, Type, TypeVar

from typing import List


from attrs import define as _attrs_define
from attrs import field as _attrs_field


from ..models.policy_change_activated_status import PolicyChangeActivatedStatus


T = TypeVar("T", bound="PolicyChangeActivated")


@_attrs_define
class PolicyChangeActivated:
    """
    Attributes:
        status (PolicyChangeActivatedStatus):
        change_id (str):
        snapshot_before (str): Snapshot of the replaced bundles; empty when there were none.
        snapshot_after (str): Snapshot of the activated bundles; empty when there are none.
    """

    status: PolicyChangeActivatedStatus
    change_id: str
    snapshot_before: str
    snapshot_after: str
    additional_properties: Dict[str, Any] = _attrs_field(init=False, factory=dict)

    def to_dict(self) -> Dict[str, Any]:
        status = self.status.value

        change_id = self.change_id

        snapshot_before = self.snapshot_before

        snapshot_after = self.snapshot_after

        field_dict: Dict[str, Any] = {}
        field_dict.update(self.additional_properties)
        field_dict.update(
            {
                "status": status,
                "change_id": change_id,
                "snapshot_before": snapshot_before,
                "snapshot_after": snapshot_after,
            }
        )

        return field_dict

    @classmethod
    def from_dict(cls: Type[T], src_dict: Dict[str, Any]) -> T:
        d = src_dict.copy()
        status = PolicyChangeActivatedStatus(d.pop("status"))

        change_id = d.pop("change_id")

        snapshot_before = d.pop("snapshot_before")

        snapshot_after = d.pop("snapshot_after")

        policy_change_activated = cls(
            status=status,
            change_id=change_id,
            snapshot_before=snapshot_before,
            snapshot_after=snapshot_after,
        )

        policy_change_activated.additional_properties = d
        return policy_change_activated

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
