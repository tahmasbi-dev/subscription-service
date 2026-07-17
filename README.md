Plan	/admin/plans	POST	Create a new plan
Plan	/admin/plans	GET	List all plans (admin)
Plan	/admin/plans/{id}	GET	Get a plan by ID
Plan	/admin/plans/{id}	PUT	Update a plan
Plan	/admin/plans/{id}/restore	PATCH	Restore a plan
Plan	/admin/plans/{id}/deactivate	PATCH	Deactivate a plan

Subscription	/subscriptions/plans	GET	List available plans for user's roles
Subscription	/subscriptions/status	GET	Get current subscription status
Subscription	/subscriptions/purchase	POST	Purchase a subscription (returns payment URL)
Subscription	/subscriptions/renew	POST	Manually renew subscription
Subscription	/subscriptions/auto-renew/cancel	POST	Cancel auto-renew
Subscription	/subscriptions/auto-renew/enable	POST	Enable auto-renew