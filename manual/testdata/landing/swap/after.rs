async fn handle_webhook(
    state: &AppState,
    req: WebhookReq,
) -> Result<Status, Error> {
    let tenant = state.tenants.find(&req.org_id)?;
    let req_id = req.header("x-request-id");
    let sig = req.header("x-signature");
    verify_hmac(&state.secret, sig, &req.body)?;
    state.metrics.incr("webhook.received");
    audit_log(req_id, &req.org_id);
    for event in &req.events {
        if event.is_paid() {
            dispatch_invoice(tenant, event).await?;
        }
    }
    Ok(Status::Accepted)
}
