package transbank

// TransactionCreating is dispatched before a Webpay transaction is created.
type TransactionCreating struct{ Request APIRequest }

// TransactionCreated is dispatched after a Webpay transaction was created.
type TransactionCreated struct {
	Request  APIRequest
	Response Response
}

// TransactionCompleted is dispatched after a Webpay transaction was committed,
// refunded or captured.
type TransactionCompleted struct {
	Request     APIRequest
	Transaction Transaction
}

// RegistrationStarting is dispatched before a Oneclick registration starts.
type RegistrationStarting struct{ Request APIRequest }

// RegistrationStarted is dispatched after a Oneclick registration started.
type RegistrationStarted struct {
	Request  APIRequest
	Response Response
}

// RegistrationFinishing is dispatched before a Oneclick registration is
// confirmed.
type RegistrationFinishing struct{ Request APIRequest }

// RegistrationFinished is dispatched after a Oneclick registration was
// confirmed.
type RegistrationFinished struct {
	Request     APIRequest
	Transaction Transaction
}

// RegistrationDeleting is dispatched before a Oneclick registration is
// deleted.
type RegistrationDeleting struct{ Request APIRequest }

// RegistrationDeleted is dispatched after a Oneclick registration was deleted.
type RegistrationDeleted struct{ Request APIRequest }

// TransactionDetailedCharging is dispatched before a Oneclick charge.
type TransactionDetailedCharging struct{ Request APIRequest }

// TransactionDetailedCharged is dispatched after a Oneclick charge.
type TransactionDetailedCharged struct {
	Request     APIRequest
	Transaction TransactionDetailed
}

// TransactionDetailedRetrieving is dispatched before the status of a Oneclick
// transaction is retrieved.
type TransactionDetailedRetrieving struct {
	Request  APIRequest
	BuyOrder string
}

// TransactionDetailedRetrieved is dispatched after the status of a Oneclick
// transaction was retrieved.
type TransactionDetailedRetrieved struct {
	Request     APIRequest
	Transaction TransactionDetailed
}

// TransactionDetailedRefunding is dispatched before a Oneclick refund.
type TransactionDetailedRefunding struct{ Request APIRequest }

// TransactionDetailedRefunded is dispatched after a Oneclick refund.
type TransactionDetailedRefunded struct {
	Request     APIRequest
	Transaction TransactionDetailed
}

// TransactionDetailedCapturing is dispatched before a Oneclick capture.
type TransactionDetailedCapturing struct{ Request APIRequest }

// TransactionDetailedCaptured is dispatched after a Oneclick capture.
type TransactionDetailedCaptured struct {
	Request     APIRequest
	Transaction TransactionDetailed
}
