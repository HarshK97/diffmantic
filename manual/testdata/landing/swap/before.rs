async fn handle_webhook(
    state: &AppState,
    req: WebhookReq,
) -> Result<Status, Error> {
    for event in &req.events {
        let tenant = state.tenants.find(&req.org_id)?;
        if event.is_paid() {
            dispatch_invoice(tenant, event).await?;
        }
    }
    let req_id = req.header("x-request-id");
    let sig = req.header("x-signature");
    verify_hmac(&state.secret, sig, &req.body)?;
    state.metrics.incr("webhook.received");
    audit_log(req_id, &req.org_id);
    Ok(Status::Accepted)
}
