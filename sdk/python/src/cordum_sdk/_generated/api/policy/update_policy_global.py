from http import HTTPStatus
from typing import Any, Dict, Optional, Union, cast

import httpx

from ...client import AuthenticatedClient, Client
from ...types import Response
from ... import errors

from ...models.error import Error
from ...models.policy_global_document import PolicyGlobalDocument
from ...models.update_policy_global_request import UpdatePolicyGlobalRequest
from typing import cast
from typing import Dict


def _get_kwargs(
    *,
    body: UpdatePolicyGlobalRequest,
    x_tenant_id: str,
) -> Dict[str, Any]:
    headers: Dict[str, Any] = {}
    headers["X-Tenant-ID"] = x_tenant_id

    _kwargs: Dict[str, Any] = {
        "method": "put",
        "url": "/api/v1/policy/global",
    }

    _body = body.to_dict()

    _kwargs["json"] = _body
    headers["Content-Type"] = "application/json"

    _kwargs["headers"] = headers
    return _kwargs


def _parse_response(
    *, client: Union[AuthenticatedClient, Client], response: httpx.Response
) -> Optional[Union[Any, Error, PolicyGlobalDocument]]:
    if response.status_code == 200:
        response_200 = PolicyGlobalDocument.from_dict(response.json())

        return response_200
    if response.status_code == 202:
        response_202 = cast(Any, None)
        return response_202
    if response.status_code == 400:
        response_400 = Error.from_dict(response.json())

        return response_400
    if response.status_code == 401:
        response_401 = cast(Any, None)
        return response_401
    if response.status_code == 403:
        response_403 = cast(Any, None)
        return response_403
    if response.status_code == 409:
        response_409 = Error.from_dict(response.json())

        return response_409
    if response.status_code == 503:
        response_503 = Error.from_dict(response.json())

        return response_503
    if response.status_code == 500:
        response_500 = cast(Any, None)
        return response_500
    if client.raise_on_unexpected_status:
        raise errors.UnexpectedStatus(response.status_code, response.content)
    else:
        return None


def _build_response(
    *, client: Union[AuthenticatedClient, Client], response: httpx.Response
) -> Response[Union[Any, Error, PolicyGlobalDocument]]:
    return Response(
        status_code=HTTPStatus(response.status_code),
        content=response.content,
        headers=response.headers,
        parsed=_parse_response(client=client, response=response),
    )


def sync_detailed(
    *,
    client: Union[AuthenticatedClient, Client],
    body: UpdatePolicyGlobalRequest,
    x_tenant_id: str,
) -> Response[Union[Any, Error, PolicyGlobalDocument]]:
    """Atomically update the unified Global policy authority

     EDGE-052 — atomically writes one or more sections of the Global
    policy. Sections not present in the request body are left
    unchanged. A `snapshot_version` field on the request acts as
    optimistic concurrency: when non-empty and != the current
    snapshot the request is rejected with 409 Conflict.

    Args:
        x_tenant_id (str):
        body (UpdatePolicyGlobalRequest):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Response[Union[Any, Error, PolicyGlobalDocument]]
    """

    kwargs = _get_kwargs(
        body=body,
        x_tenant_id=x_tenant_id,
    )

    response = client.get_httpx_client().request(
        **kwargs,
    )

    return _build_response(client=client, response=response)


def sync(
    *,
    client: Union[AuthenticatedClient, Client],
    body: UpdatePolicyGlobalRequest,
    x_tenant_id: str,
) -> Optional[Union[Any, Error, PolicyGlobalDocument]]:
    """Atomically update the unified Global policy authority

     EDGE-052 — atomically writes one or more sections of the Global
    policy. Sections not present in the request body are left
    unchanged. A `snapshot_version` field on the request acts as
    optimistic concurrency: when non-empty and != the current
    snapshot the request is rejected with 409 Conflict.

    Args:
        x_tenant_id (str):
        body (UpdatePolicyGlobalRequest):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Union[Any, Error, PolicyGlobalDocument]
    """

    return sync_detailed(
        client=client,
        body=body,
        x_tenant_id=x_tenant_id,
    ).parsed


async def asyncio_detailed(
    *,
    client: Union[AuthenticatedClient, Client],
    body: UpdatePolicyGlobalRequest,
    x_tenant_id: str,
) -> Response[Union[Any, Error, PolicyGlobalDocument]]:
    """Atomically update the unified Global policy authority

     EDGE-052 — atomically writes one or more sections of the Global
    policy. Sections not present in the request body are left
    unchanged. A `snapshot_version` field on the request acts as
    optimistic concurrency: when non-empty and != the current
    snapshot the request is rejected with 409 Conflict.

    Args:
        x_tenant_id (str):
        body (UpdatePolicyGlobalRequest):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Response[Union[Any, Error, PolicyGlobalDocument]]
    """

    kwargs = _get_kwargs(
        body=body,
        x_tenant_id=x_tenant_id,
    )

    response = await client.get_async_httpx_client().request(**kwargs)

    return _build_response(client=client, response=response)


async def asyncio(
    *,
    client: Union[AuthenticatedClient, Client],
    body: UpdatePolicyGlobalRequest,
    x_tenant_id: str,
) -> Optional[Union[Any, Error, PolicyGlobalDocument]]:
    """Atomically update the unified Global policy authority

     EDGE-052 — atomically writes one or more sections of the Global
    policy. Sections not present in the request body are left
    unchanged. A `snapshot_version` field on the request acts as
    optimistic concurrency: when non-empty and != the current
    snapshot the request is rejected with 409 Conflict.

    Args:
        x_tenant_id (str):
        body (UpdatePolicyGlobalRequest):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Union[Any, Error, PolicyGlobalDocument]
    """

    return (
        await asyncio_detailed(
            client=client,
            body=body,
            x_tenant_id=x_tenant_id,
        )
    ).parsed
